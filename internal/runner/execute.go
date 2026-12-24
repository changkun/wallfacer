// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// tryAutoRetry checks whether the task should be automatically retried given
// the failure category. It returns true and resets the task to backlog when:
//   - the per-category budget is > 0, AND
//   - the total auto-retry count is < constants.MaxAutoRetries.
//
// The caller must set statusSet=true before calling and return immediately
// when tryAutoRetry returns true, so the deferred guard does not overwrite
// the backlog status.
func (r *Runner) tryAutoRetry(bgCtx context.Context, taskID uuid.UUID, category store.FailureCategory) bool {
	t, err := r.taskStore(taskID).GetTask(bgCtx, taskID)
	if err != nil {
		return false
	}
	if !store.IsAutoRetryEligible(*t, category) {
		return false
	}
	if err := r.taskStore(taskID).IncrementAutoRetryCount(bgCtx, taskID, category); err != nil {
		logger.Runner.Warn("tryAutoRetry: IncrementAutoRetryCount failed", "task", taskID, "category", category, "error", err)
		return false
	}
	// Re-read to get the updated count for the event message.
	if updated, err := r.taskStore(taskID).GetTask(bgCtx, taskID); err == nil {
		_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

			"message": fmt.Sprintf("auto-retry %d/%d after %s",
				updated.AutoRetryCount, constants.MaxAutoRetries, category),
		})
	}
	_ = r.taskStore(taskID).UpdateTaskStatus(bgCtx, taskID, store.TaskStatusBacklog)

	return true
}

// Run is the main task execution loop. It sets up worktrees, runs the agent
// in a container, handles auto-continue turns, and transitions the task to the
// appropriate terminal state (done/waiting/failed).
func (r *Runner) Run(taskID uuid.UUID, prompt, sessionID string, resumedFromWaiting bool) {
	bgCtx := r.shutdownCtx

	// Close the feedback_waiting span opened when the task entered waiting.
	if resumedFromWaiting {
		_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSpanEnd, store.SpanData{Phase: "feedback_waiting", Label: "feedback_waiting"})

	}

	// Guard: if this goroutine returns without explicitly setting the task
	// status (panic, early error), move to "failed" so the task doesn't
	// stay stuck in "in_progress" forever. Every exit path in the turn loop
	// must set statusSet=true before returning; the defer only fires when
	// an unexpected code path (e.g. panic recovery) skips the explicit transition.
	statusSet := false
	defer func() {
		if p := recover(); p != nil {
			logger.Runner.Error("run panic", "task", taskID, "panic", p)
		}
		if !statusSet {
			category := store.FailureCategoryUnknown
			_ = r.taskStore(taskID).SetTaskFailureCategory(bgCtx, taskID, category)

			if r.tryAutoRetry(bgCtx, taskID, category) {
				return
			}
			_ = r.taskStore(taskID).UpdateTaskStatus(bgCtx, taskID, store.TaskStatusFailed)

			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeStateChange,

				store.NewStateChangeData(store.TaskStatusInProgress, store.TaskStatusFailed, store.TriggerSystem, nil))
		}
	}()
	// The per-task oversight mutex is intentionally NOT deleted here. Background
	// oversight generations (brainstorm/budget/end_turn) and the periodic worker
	// can outlive Run; deleting the entry would let a later oversightLock hand out
	// a fresh mutex, breaking serialization and racing two writers on
	// oversight.json. The entry is a single small *sync.Mutex per distinct task
	// ID, so retaining it for the server's lifetime is negligible.

	task, err := r.taskStore(taskID).GetTask(bgCtx, taskID)
	if err != nil {
		logger.Runner.Error("get task", "task", taskID, "error", err)
		return // defer moves to "failed"
	}

	// Record the execution environment for reproducibility auditing.
	execEnv := r.captureExecutionEnvironment(*task)
	if err := r.taskStore(taskID).UpdateTaskEnvironment(bgCtx, taskID, execEnv); err != nil {
		slog.Warn("failed to record execution environment", "task", taskID, "err", err)
		// non-fatal: continue execution
	}

	// Resolve the task's flow: task.FlowID when it names a registered flow,
	// otherwise "implement". The implement path stays on the turn loop
	// below (multi-turn semantics the linear engine does not express
	// yet); any other flow runs through the flow engine.
	flows := r.flows.get()
	flowSlug := flows.ResolveForTask(task)

	// A flow marked Agentic (a delegating fleet, or a pinned chain saved with
	// the flag) runs through the in-process topos agent-graph runtime
	// (internal/agentgraph) rather than the flow engine. The flow is compiled
	// into a topos.Region and run on the model the env file configures; a run
	// without a model credential is refused before worktree setup. The run
	// executes in the task worktree, which is set up below, and driveToposRun
	// persists the trace, then commits and merges the worktree. It has no test
	// step and no oversight, and the task passes through waiting to done
	// without stopping there.
	agenticFlow, foundAgenticFlow := flows.Get(flowSlug)
	agentic := foundAgenticFlow && agenticFlow.Agentic

	// Non-implement flows: run through the flow engine.
	// The engine walks the flow's steps linearly (with parallel-sibling
	// fan-out) and launches each agent via Runner.RunAgent. The
	// implement flow stays on the turn loop below because it needs
	// multi-turn semantics the engine does not express yet.
	//
	// This branch returns before worktree setup, so the steps run in the
	// workspace folders themselves and nothing is committed: the task walks
	// waiting -> committing -> done without calling the commit pipeline. That
	// is a known gap of the fixed-sequence path, not a guarantee.
	if !agentic && flowSlug != "implement" {
		statusSet = true
		f, ok := flows.Get(flowSlug)
		if !ok {
			err := fmt.Errorf("unknown flow %q", flowSlug)
			logger.Runner.Error("flow resolve", "task", taskID, "error", err)
			_ = r.taskStore(taskID).UpdateTaskStatus(bgCtx, taskID, store.TaskStatusFailed)
			_ = r.taskStore(taskID).SetTaskFailureCategory(bgCtx, taskID, classifyFailure(err))
			_ = r.taskStore(taskID).UpdateTaskResult(bgCtx, taskID, err.Error(), "", "", 0)
			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeError, map[string]string{"error": err.Error()})
			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeStateChange,
				store.NewStateChangeData(store.TaskStatusInProgress, store.TaskStatusFailed, store.TriggerSystem, nil))
			return
		}
		flowTimeout := time.Duration(task.Timeout) * time.Minute
		if flowTimeout <= 0 {
			flowTimeout = constants.DefaultTaskTimeout
		}
		flowCtx, flowCancel := context.WithTimeout(bgCtx, flowTimeout)
		defer flowCancel()
		if runErr := r.flowEngine.Execute(flowCtx, f, task); runErr != nil {
			if cur, _ := r.taskStore(taskID).GetTask(bgCtx, taskID); cur != nil && cur.Status == store.TaskStatusCancelled {
				return
			}
			category := classifyFailure(runErr)
			_ = r.taskStore(taskID).SetTaskFailureCategory(bgCtx, taskID, category)
			if r.tryAutoRetry(bgCtx, taskID, category) {
				return
			}
			_ = r.taskStore(taskID).UpdateTaskStatus(bgCtx, taskID, store.TaskStatusFailed)
			_ = r.taskStore(taskID).UpdateTaskResult(bgCtx, taskID, runErr.Error(), "", "", 0)
			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeError, map[string]string{"error": runErr.Error()})
			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeStateChange,
				store.NewStateChangeData(store.TaskStatusInProgress, store.TaskStatusFailed, store.TriggerSystem, nil))
			return
		}
		// Follow the in_progress → waiting → committing → done path
		// (the state machine does not allow a direct in_progress → done
		// transition).
		_ = r.taskStore(taskID).UpdateTaskStatus(bgCtx, taskID, store.TaskStatusWaiting)
		_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeStateChange,
			store.NewStateChangeData(store.TaskStatusInProgress, store.TaskStatusWaiting, store.TriggerSystem, nil))
		_ = r.taskStore(taskID).UpdateTaskStatus(bgCtx, taskID, store.TaskStatusCommitting)
		_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeStateChange,
			store.NewStateChangeData(store.TaskStatusWaiting, store.TaskStatusCommitting, store.TriggerSystem, nil))
		_ = r.taskStore(taskID).UpdateTaskStatus(bgCtx, taskID, store.TaskStatusDone)
		_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeStateChange,
			store.NewStateChangeData(store.TaskStatusCommitting, store.TaskStatusDone, store.TriggerSystem, nil))
		return
	}

	// Native Topos harness: an implement-path task whose resolved harness runs
	// in-process executes as a single in-process topos agent (a one-node region)
	// instead of launching a subprocess harness. Agentic flows share its worktree
	// setup below but dispatch through their compiled region. Dispatch happens
	// after worktree setup, so the agent's tools run in the task's worktree;
	// the oversight worker and turn loop are skipped for it, and driveToposRun
	// commits and merges without stopping in waiting. While harness.Default() is
	// Claude this only triggers for a task explicitly pinned to the topos
	// harness. A test run of such a task stays on the turn loop, where the
	// testing activity resolves to the default subprocess harness.
	nativeTopos := !task.IsTestRun && harness.InProcess(r.sandboxForTask(task))
	toposRun := agentic || nativeTopos

	// An in-process run needs a model config. Resolve it here, before the
	// worktree is set up, so a run that has none (no model credential, or a
	// secret store that cannot be read) is refused with nothing created and
	// nothing run on its behalf.
	if toposRun {
		if _, cfgErr := r.agenticModelConfig(); cfgErr != nil {
			statusSet = true
			r.failToposRun(bgCtx, taskID, cfgErr)
			return
		}
	}

	isTestRun := task.IsTestRun

	// Extract per-task model override (empty string means use global default).
	modelOverride := task.EffectiveModel()

	// Apply per-task total timeout across all turns.
	timeout := time.Duration(task.Timeout) * time.Minute
	if timeout <= 0 {
		timeout = constants.DefaultTaskTimeout
	}
	ctx, cancel := context.WithTimeout(bgCtx, timeout)
	defer cancel()

	// Launch periodic oversight generation while the turn-loop executes.
	// The goroutine exits when Run returns (oversightCancel is deferred).
	// Skip for test runs — those are short verification passes where the
	// implementation oversight is already finalized — and for native topos
	// runs, which produce their own live trace and never enter the turn loop.
	if !isTestRun && !toposRun {
		oversightCtx, oversightCancel := context.WithCancel(ctx)
		defer oversightCancel()
		go r.periodicOversightWorker(oversightCtx, taskID)
	}

	// Set up worktrees only if not already present.
	worktreePaths := task.WorktreePaths
	var branchName string
	needSetup := len(worktreePaths) == 0
	if !needSetup {
		for repo, wt := range worktreePaths {
			if err := checkWorktree(repo, wt); err != nil {
				logger.Runner.Warn("worktree needs repair", "task", taskID, "error", err)
				needSetup = true
			}
		}
	}
	if needSetup {
		_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSpanStart, store.SpanData{Phase: "worktree_setup", Label: "worktree_setup"})

		// A retry counts its turns from zero and may begin again at the head
		// of the repository; a task that goes on must find its work.
		worktreePaths, branchName, err = r.ensureTaskWorktrees(taskID, task.WorktreePaths, task.BranchName, task.Turns == 0)
		_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSpanEnd, store.SpanData{Phase: "worktree_setup", Label: "worktree_setup"})

		if err != nil {
			logger.Runner.Error("setup worktrees", "task", taskID, "error", err)
			statusSet = true
			_ = r.taskStore(taskID).UpdateTaskStatus(bgCtx, taskID, store.TaskStatusFailed)

			_ = r.taskStore(taskID).SetTaskFailureCategory(bgCtx, taskID, store.FailureCategoryWorktree)

			_ = r.taskStore(taskID).UpdateTaskResult(bgCtx, taskID, err.Error(), sessionID, "", task.Turns)

			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeError, map[string]string{"error": err.Error()})

			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeStateChange,

				store.NewStateChangeData(store.TaskStatusInProgress, store.TaskStatusFailed, store.TriggerSystem, nil))
			return
		}
		if err := r.taskStore(taskID).UpdateTaskWorktrees(bgCtx, taskID, worktreePaths, branchName); err != nil {
			logger.Runner.Error("save worktree paths", "task", taskID, "error", err)
		}
	}

	// Agentic flow dispatch: now that the worktree exists, run the compiled
	// multi-agent region rooted there so its edits enter the shared commit path.
	if agentic {
		statusSet = true
		r.runAgenticFlow(bgCtx, taskID, *task, agenticFlow, prompt, r.homeOf(taskID).workDir(worktreePaths))
		return
	}

	// Native Topos harness dispatch: now that the worktree exists, run the task
	// as a single in-process topos agent rooted at that worktree (so its tools
	// edit the real repo), bypassing the subprocess turn loop below.
	if nativeTopos {
		statusSet = true
		r.runNativeTopos(bgCtx, taskID, *task, prompt, r.homeOf(taskID).workDir(worktreePaths))
		return
	}

	turns := task.Turns

	// An agent that starts over, or one without sessions, has to be told the
	// whole task again and what this run was started for.
	freshPrompt := prompt
	if !isTestRun && prompt != task.Prompt {
		freshPrompt = task.Prompt + "\n\n" + prompt
	}

	// testSessionID tracks the test agent's session across turns so that
	// multi-turn test runs (max_tokens/pause_turn) can resume their own
	// session rather than starting a fresh empty-prompt session.
	// It is kept separate from sessionID which holds the implementation session.
	var testSessionID string

	// NOTE: The agent's -p --resume mode reports per-invocation totals for both
	// cost (total_cost_usd) and usage tokens — they are NOT session-cumulative.
	// Each container invocation's values represent only that invocation's
	// consumption, so we accumulate them directly without delta subtraction.

	// Prepare board context and sibling mounts in a single fused call.
	var siblingMounts map[string]map[string]string
	_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSpanStart, store.SpanData{Phase: "board_context", Label: "board_context"})

	boardJSON, siblingMounts, boardErr := r.generateBoardContextAndMounts(taskID, task.MountWorktrees)
	if boardErr != nil {
		logger.Runner.Warn("board context failed", "task", taskID, "error", boardErr)
	}
	var boardDir string
	if boardJSON != nil {
		boardDir, boardErr = writeBoardDir(boardJSON, r.tmpDir)
		if boardErr != nil {
			logger.Runner.Warn("board context write failed", "task", taskID, "error", boardErr)
		}
	}
	_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSpanEnd, store.SpanData{Phase: "board_context", Label: "board_context"})

	defer func() {
		if boardDir != "" {
			_ = os.RemoveAll(boardDir)

		}
	}()

	for {
		turns++
		logger.Runner.Info("turn", "task", taskID, "turn", turns, "session", sessionID, "timeout", timeout)

		// Refresh board.json and sibling mounts before each turn so they reflect latest state.
		if boardDir != "" {
			boardRefreshLabel := fmt.Sprintf("board_context_%d", turns)
			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSpanStart, store.SpanData{Phase: "board_context", Label: boardRefreshLabel})

			if data, mounts, err := r.generateBoardContextAndMounts(taskID, task.MountWorktrees); err == nil {
				_ = os.WriteFile(filepath.Join(boardDir, "board.json"), data, 0644)

				siblingMounts = mounts
			}
			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSpanEnd, store.SpanData{Phase: "board_context", Label: boardRefreshLabel})

		}

		turnLabel := fmt.Sprintf("implementation_%d", turns)
		if isTestRun {
			turnLabel = fmt.Sprintf("test_%d", turns)
		}
		_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSpanStart, store.SpanData{Phase: "agent_turn", Label: turnLabel})

		role := agents.Implementation
		if isTestRun {
			role = agents.Testing
		}
		res, err := r.runTaskAgent(ctx, role, task, prompt, runAgentOpts{
			Session: sessionID, Fresh: freshPrompt, Model: modelOverride, Turn: turns,
			Worktrees: worktreePaths, Env: boardEnv(boardDir, siblingMounts),
		})
		var output *agentOutput
		var rawStdout, rawStderr []byte
		if res != nil {
			output, rawStdout, rawStderr = res.Output, res.RawStdout, res.RawStderr
		}
		reported, isError := errors.AsType[*agentError](err)
		if isError {
			err = nil
		}
		_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSpanEnd, store.SpanData{Phase: "agent_turn", Label: turnLabel})

		if saveErr := r.taskStore(taskID).SaveTurnOutput(bgCtx, taskID, turns, rawStdout, rawStderr); saveErr != nil {
			logger.Runner.Error("save turn output", "task", taskID, "turn", turns, "error", saveErr)
		}
		if captureErr := r.captureTaskCommits(bgCtx, taskID, turns, worktreePaths); captureErr != nil {
			r.failCommitHistory(bgCtx, taskID, captureErr)
			statusSet = true
			return
		}

		if len(rawStderr) > 0 {
			stderrFile := fmt.Sprintf("turn-%04d.stderr.txt", turns)
			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

				"stderr_file": stderrFile,
				"turn":        fmt.Sprintf("%d", turns),
			})
		}
		if err != nil {
			// Try to salvage session_id from partial output so the task
			// can be resumed even when the container fails (e.g. timeout).
			if sessionID == "" && output != nil {
				sessionID = output.SessionID
			}

			// If resume produced empty output, drop the session and retry.
			if sessionID != "" && (errors.Is(err, errEmptyOutput) || errors.Is(err, errSessionLost)) {
				logger.Runner.Warn("resume produced empty output, retrying without session",
					"task", taskID, "session", sessionID)
				_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

					"result": "Session resume failed (empty output). Retrying with fresh session...",
				})
				sessionID = ""
				prompt = freshPrompt
				continue
			}

			logger.Runner.Error("container error", "task", taskID, "error", err)
			// Don't overwrite a cancelled status.
			if cur, _ := r.taskStore(taskID).GetTask(bgCtx, taskID); cur != nil && cur.Status == store.TaskStatusCancelled {
				statusSet = true
				return
			}
			category := classifyFailure(err)
			_ = r.taskStore(taskID).SetTaskFailureCategory(bgCtx, taskID, category)

			_ = r.taskStore(taskID).UpdateTaskResult(bgCtx, taskID, err.Error(), sessionID, "", turns)

			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeError, map[string]string{"error": err.Error()})

			statusSet = true
			if r.tryAutoRetry(bgCtx, taskID, category) {
				return
			}
			_ = r.taskStore(taskID).UpdateTaskStatus(bgCtx, taskID, store.TaskStatusFailed)

			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeStateChange,

				store.NewStateChangeData(store.TaskStatusInProgress, store.TaskStatusFailed, store.TriggerSystem, nil))
			return
		}

		_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeOutput, map[string]string{

			"result":      output.Result,
			"stop_reason": output.StopReason,
			"session_id":  output.SessionID,
		})

		// Supersede the best-effort requested model captured at task start
		// (often empty when the harness self-selects) with the model the
		// harness actually reported. The init line carries it on the first
		// turn; read-modify-write execEnv so the other provenance fields are
		// preserved, and only rewrite when the model changed.
		if output.ObservedModel != "" && output.ObservedModel != execEnv.ModelName {
			execEnv.ModelName = output.ObservedModel
			if err := r.taskStore(taskID).UpdateTaskEnvironment(bgCtx, taskID, execEnv); err != nil {
				slog.Warn("failed to update execution environment with observed model", "task", taskID, "err", err)
			}
		}

		if isTestRun {
			// During a test run, preserve the implementation agent's result and
			// session ID — only track the turn count so progress is visible.
			// Also capture the test agent's session ID for multi-turn continuation.
			if output.SessionID != "" {
				testSessionID = output.SessionID
			}
			_ = r.taskStore(taskID).UpdateTaskTurns(bgCtx, taskID, turns)

		} else {
			if output.SessionID != "" {
				sessionID = output.SessionID
			}
			_ = r.taskStore(taskID).UpdateTaskResult(bgCtx, taskID, output.Result, sessionID, output.StopReason, turns)

		}

		// Budget guardrail: pause the task when accumulated spend exceeds user-set limits.
		if currentTask, gErr := r.taskStore(taskID).GetTask(bgCtx, taskID); gErr == nil {
			u := currentTask.Usage
			totalInputTokens := u.InputTokens + u.CacheReadInputTokens + u.CacheCreationTokens
			budgetExceeded := (currentTask.MaxCostUSD > 0 && u.CostUSD >= currentTask.MaxCostUSD) ||
				(currentTask.MaxInputTokens > 0 && totalInputTokens >= currentTask.MaxInputTokens)
			if budgetExceeded {
				var reason string
				if currentTask.MaxCostUSD > 0 && u.CostUSD >= currentTask.MaxCostUSD {
					reason = fmt.Sprintf("cost budget exceeded: $%.4f of $%.4f", u.CostUSD, currentTask.MaxCostUSD)
				} else {
					reason = fmt.Sprintf("token budget exceeded: %d of %d input tokens", totalInputTokens, currentTask.MaxInputTokens)
				}
				statusSet = true
				_ = r.taskStore(taskID).UpdateTaskStatus(bgCtx, taskID, store.TaskStatusWaiting)

				_ = r.taskStore(taskID).SetTaskFailureCategory(bgCtx, taskID, store.FailureCategoryBudget)

				_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeStateChange,

					store.NewStateChangeData(store.TaskStatusInProgress, store.TaskStatusWaiting, store.TriggerSystem, nil))
				_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]any{

					"message":         reason,
					"budget_exceeded": true,
				})
				r.GenerateOversightBackground(taskID)
				_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSpanStart, store.SpanData{Phase: "feedback_waiting", Label: "feedback_waiting"})

				return
			}
		}

		if isError {
			// If the error is a stale session ("No conversation found"),
			// drop the session and retry with the original prompt instead
			// of failing permanently.
			if sessionID != "" && errors.Is(reported, errSessionLost) {
				logger.Runner.Warn("session not found, retrying without session",
					"task", taskID, "session", sessionID)
				_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

					"result": "Session expired or lost. Retrying with fresh session...",
				})
				sessionID = ""
				prompt = freshPrompt
				continue
			}
			category := classifyFailure(reported)
			_ = r.taskStore(taskID).SetTaskFailureCategory(bgCtx, taskID, category)

			statusSet = true
			if r.tryAutoRetry(bgCtx, taskID, category) {
				return
			}
			_ = r.taskStore(taskID).UpdateTaskStatus(bgCtx, taskID, store.TaskStatusFailed)

			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeStateChange,

				store.NewStateChangeData(store.TaskStatusInProgress, store.TaskStatusFailed, store.TriggerSystem, nil))
			return
		}

		// Route the agent's stop_reason to the appropriate state transition.
		// "end_turn" means the agent finished normally; "max_tokens"/"pause_turn"
		// mean it hit a limit and should auto-continue; empty/unknown means it
		// needs user feedback.
		switch output.StopReason {
		case "end_turn":
			statusSet = true
			if isTestRun {
				// Test verification complete: don't commit, return to waiting with verdict.
				r.finalizeTestRun(bgCtx, taskID, *task, output.Result)
				return
			}
			// Move to waiting for human review. Auto-submit (if enabled)
			// will pick up the task and run the commit pipeline.
			r.GenerateOversightBackground(taskID)
			_ = r.taskStore(taskID).UpdateTaskStatus(bgCtx, taskID, store.TaskStatusWaiting)

			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeStateChange,

				store.NewStateChangeData(store.TaskStatusInProgress, store.TaskStatusWaiting, store.TriggerSystem, nil))
			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

				"result": "Task complete — awaiting review.",
			})
			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSpanStart, store.SpanData{Phase: "feedback_waiting", Label: "feedback_waiting"})

			return

		case "max_tokens", "pause_turn":
			if output.StopReason == "max_tokens" {
				r.notifyStopReason(taskID, output.StopReason)
			}
			logger.Runner.Info("auto-continuing", "task", taskID, "stop_reason", output.StopReason)
			prompt = ""
			// For test runs, resume the test agent's own session rather than
			// the implementation session (which must be preserved untouched).
			if isTestRun && testSessionID != "" {
				sessionID = testSessionID
			}
			continue

		default:
			// Empty or unknown stop_reason — waiting for user feedback.
			if cur, _ := r.taskStore(taskID).GetTask(bgCtx, taskID); cur != nil && cur.Status == store.TaskStatusCancelled {
				statusSet = true
				return
			}
			statusSet = true
			if isTestRun {
				// Test run ended without an explicit stop_reason. Record
				// "fail" when no verdict is detected so the task is not auto-submitted.
				r.finalizeTestRun(bgCtx, taskID, *task, output.Result)
				return
			}
			r.GenerateOversight(taskID)
			_ = r.taskStore(taskID).UpdateTaskStatus(bgCtx, taskID, store.TaskStatusWaiting)

			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeStateChange,

				store.NewStateChangeData(store.TaskStatusInProgress, store.TaskStatusWaiting, store.TriggerSystem, nil))
			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSpanStart, store.SpanData{Phase: "feedback_waiting", Label: "feedback_waiting"})

			return
		}
	}
}
