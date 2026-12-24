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
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/gitutil"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// Compiled regex patterns for test verdict extraction. These are evaluated in
// priority order by parseTestVerdict: markdown bold markers first, then
// explicit labeled patterns, then content-level heuristics, then LLM-style
// inference. Adding a new pattern here requires updating the corresponding
// section in inferPassFromContent or parseTestVerdictFromLine.
var (
	// verdictLabelPattern detects explicit labeled verdict lines such as:
	// "Result: PASS", "Verdict: FAILED", "Status - Pass", etc.
	verdictLabelPattern = regexp.MustCompile(`(?i)\b(?:RESULT|VERDICT|STATUS|OUTCOME|CONCLUSION|SUMMARY)\s*[:\-]?\s*(PASS|PASSED|PASSING|FAIL|FAILED|FAILURE|FAILS)\b`)
	// negatedPassPattern catches explicit negative-pass language near a verdict token.
	// This is treated as a failure to avoid false positives like "NO PASS".
	negatedPassPattern = regexp.MustCompile(`(?i)\b(?:NO|NOT)\s+PASS(?:ED|ING)?\b`)

	// Content-level pass inference patterns for common test runner output formats
	// that don't use the explicit PASS/FAIL vocabulary.

	// xPassingPattern matches Mocha/Jest style: "5 passing", "5 passing (23ms)".
	xPassingPattern = regexp.MustCompile(`(?i)\b\d+\s+passing\b`)
	// allPassedPattern matches "all tests passed", "all 5 checks passed", etc.
	allPassedPattern = regexp.MustCompile(`(?i)\ball\s+(?:\d+\s+)?(?:tests?|checks?|specs?|examples?)\s+pass(?:ed)?\b`)
	// goTestOKPattern matches Go's "ok  github.com/foo/bar  0.003s" at line start.
	goTestOKPattern = regexp.MustCompile(`(?im)^ok\s+\S`)
	// buildSuccessPattern matches Maven/Gradle "BUILD SUCCESS".
	buildSuccessPattern = regexp.MustCompile(`(?i)\bBUILD\s+SUCCESS\b`)
	// nPassedPattern matches "5 passed", "5 tests passed", "5 examples passed" (pytest, rspec, etc.).
	nPassedPattern = regexp.MustCompile(`(?i)\b\d+\s+(?:tests?\s+|specs?\s+|examples?\s+)?passed\b`)
	// allGreenPattern matches "all green", "all 4 cases ... green", "(all green)", etc.
	allGreenPattern = regexp.MustCompile(`(?i)\ball\s+green\b`)
	// succeedPattern matches "passes succeed", "tests succeed", "both succeed", etc.
	succeedPattern = regexp.MustCompile(`(?i)\b(?:pass(?:es)?|tests?|both|all)\s+succeed(?:ed|s)?\b`)
	// failureInContentPattern detects non-zero failure counts used to guard
	// against false-positive pass inference in mixed output like "5 passed, 1 failed".
	failureInContentPattern = regexp.MustCompile(`(?i)\b[1-9]\d*\s+(?:tests?\s+)?(?:failed|failures?|failing)\b`)

	// LLM-style verdict inference patterns for test agents that conclude
	// everything passes but forget to emit the explicit **PASS** marker.

	// satisfiesRequirementsPattern matches "satisfies every requirement", "satisfies all requirements", etc.
	satisfiesRequirementsPattern = regexp.MustCompile(`(?i)\bsatisfies\s+(?:every|all)\s+requirement`)
	// allRequirementsMetPattern matches "all requirements are met", "all requirements met", "meets all requirements", etc.
	allRequirementsMetPattern = regexp.MustCompile(`(?i)\b(?:all\s+requirements?\s+(?:are\s+)?met|meets?\s+(?:all|every)\s+requirements?)\b`)
	// noChangesNeededPattern matches "no changes are needed", "no changes needed", "no changes required", etc.
	noChangesNeededPattern = regexp.MustCompile(`(?i)\bno\s+changes\s+(?:are\s+)?(?:needed|required|necessary)\b`)
	// correctAsWrittenPattern matches "correct as written", "correct as-is", etc.
	correctAsWrittenPattern = regexp.MustCompile(`(?i)\bcorrect\s+as[\s\-](?:written|is)\b`)
	// llmFailureGuardPattern detects explicit failure language from an LLM test
	// agent to prevent false-positive pass inference from the patterns above.
	llmFailureGuardPattern = regexp.MustCompile(`(?i)\b(?:requirement.*(?:not|un)\s*met|does\s+not\s+(?:meet|satisfy)|fail(?:s|ed)?\s+to\s+(?:meet|satisfy)|missing\s+requirement|unmet\s+requirement)\b`)
)

// classifyFailure returns the machine-readable FailureCategory for a task
// failure given the available error context. It is a pure function with no
// side effects, intended to be called immediately before a TaskStatusFailed
// transition so the category can be persisted alongside the status update.
//
// Priority order:
//  1. Context deadline exceeded → timeout
//  2. Result text contains "budget exceeded" → budget_exceeded
//  3. isError flag set by agent → agent_error
//  4. err message contains "empty output" or "exit status" → container_crash
//  5. Default → unknown
//
// The worktree_setup, sync_error, and model_credential_missing categories are
// not returned by this function — they are set directly at their respective
// call sites where the cause is unambiguous.
func classifyFailure(err error, isError bool, result string) store.FailureCategory {
	if err != nil && errors.Is(err, context.DeadlineExceeded) {
		return store.FailureCategoryTimeout
	}
	if strings.Contains(result, "budget exceeded") {
		return store.FailureCategoryBudget
	}
	if isError {
		return store.FailureCategoryAgentError
	}
	if err != nil {
		msg := err.Error()
		if strings.Contains(msg, "empty output") || strings.Contains(msg, "exit status") {
			return store.FailureCategoryContainerCrash
		}
	}
	return store.FailureCategoryUnknown
}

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
	flowSlug := "implement"
	if r.flows != nil {
		flowSlug = r.flows.ResolveForTask(task)
	}

	// A flow marked Agentic (a delegating fleet, or a pinned chain saved with
	// the flag) runs through the in-process topos agent-graph runtime
	// (internal/agentgraph) rather than the flow engine. The flow is compiled
	// into a topos.Region and run on the model the env file configures; a run
	// without a model credential is refused before worktree setup. The run
	// executes in the task worktree, which is set up below, and driveToposRun
	// persists the trace, then commits and merges the worktree. It has no test
	// step and no oversight, and the task passes through waiting to done
	// without stopping there.
	agenticFlow, foundAgenticFlow := r.flowBySlug(flowSlug)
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
	if !agentic && flowSlug != "implement" && r.flowEngine != nil {
		statusSet = true
		f, ok := r.flows.Get(flowSlug)
		if !ok {
			err := fmt.Errorf("unknown flow %q", flowSlug)
			logger.Runner.Error("flow resolve", "task", taskID, "error", err)
			_ = r.taskStore(taskID).UpdateTaskStatus(bgCtx, taskID, store.TaskStatusFailed)
			_ = r.taskStore(taskID).SetTaskFailureCategory(bgCtx, taskID, classifyFailure(err, false, ""))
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
			category := classifyFailure(runErr, false, "")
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
		// Verify stored paths still exist on disk and are valid git repos.
		// A directory can exist but have a broken .git link (e.g. if the
		// container deleted the .git file), so check both.
		for _, wt := range worktreePaths {
			if _, statErr := os.Stat(wt); statErr != nil {
				logger.Runner.Warn("stored worktree path missing, will recreate",
					"task", taskID, "path", wt)
				needSetup = true
				break
			}
			if !gitutil.IsGitRepo(wt) {
				logger.Runner.Warn("stored worktree path is not a valid git repo, will recreate",
					"task", taskID, "path", wt)
				needSetup = true
				break
			}
		}
	}
	if needSetup {
		_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSpanStart, store.SpanData{Phase: "worktree_setup", Label: "worktree_setup"})

		// Use ensureTaskWorktrees with the stored paths and branch name so
		// that existing branches are reattached (preserving committed changes)
		// rather than creating fresh worktrees from HEAD. When the task has
		// no stored paths (first run), this falls back to setupWorktrees
		// behavior which uses r.Workspaces().
		if len(task.WorktreePaths) > 0 {
			worktreePaths, branchName, err = r.ensureTaskWorktrees(taskID, task.WorktreePaths, task.BranchName)
		} else {
			worktreePaths, branchName, err = r.setupWorktrees(taskID)
		}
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
		r.runAgenticFlow(bgCtx, taskID, *task, agenticFlow, prompt, firstWorktreePath(worktreePaths))
		return
	}

	// Native Topos harness dispatch: now that the worktree exists, run the task
	// as a single in-process topos agent rooted at that worktree (so its tools
	// edit the real repo), bypassing the subprocess turn loop below.
	if nativeTopos {
		statusSet = true
		r.runNativeTopos(bgCtx, taskID, *task, prompt, firstWorktreePath(worktreePaths))
		return
	}

	turns := task.Turns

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

		runActivity := activityImplementation
		if isTestRun {
			runActivity = activityTesting
		}
		turnLabel := fmt.Sprintf("implementation_%d", turns)
		if isTestRun {
			turnLabel = fmt.Sprintf("test_%d", turns)
		}
		_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSpanStart, store.SpanData{Phase: "agent_turn", Label: turnLabel})

		output, rawStdout, rawStderr, err := r.runContainer(ctx, taskID, prompt, sessionID, worktreePaths, boardDir, siblingMounts, modelOverride, runActivity)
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
			if sessionID == "" && len(rawStdout) > 0 {
				if sid := extractSessionID(rawStdout); sid != "" {
					sessionID = sid
				}
			}

			// If resume produced empty output, drop the session and retry.
			if sessionID != "" && strings.Contains(err.Error(), "empty output from container") {
				logger.Runner.Warn("resume produced empty output, retrying without session",
					"task", taskID, "session", sessionID)
				_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

					"result": "Session resume failed (empty output). Retrying with fresh session...",
				})
				sessionID = ""
				prompt = task.Prompt
				continue
			}

			logger.Runner.Error("container error", "task", taskID, "error", err)
			// Don't overwrite a cancelled status.
			if cur, _ := r.taskStore(taskID).GetTask(bgCtx, taskID); cur != nil && cur.Status == store.TaskStatusCancelled {
				statusSet = true
				return
			}
			category := classifyFailure(err, false, "")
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

		// Accumulate per-invocation cost and token values directly.
		// Attribute to Test sub-agent when in test mode, Implementation otherwise.
		subAgent := store.SandboxActivityImplementation
		if isTestRun {
			subAgent = store.SandboxActivityTest
		}
		_ = r.taskStore(taskID).AccumulateSubAgentUsage(bgCtx, taskID, subAgent, store.TaskUsage{

			InputTokens:          output.Usage.InputTokens,
			OutputTokens:         output.Usage.OutputTokens,
			CacheReadInputTokens: output.Usage.CacheReadInputTokens,
			CacheCreationTokens:  output.Usage.CacheCreationInputTokens,
			CostUSD:              output.TotalCostUSD,
		})
		if err := r.taskStore(taskID).AppendTurnUsage(task.ID, store.TurnUsageRecord{
			Turn:                 turns,
			Timestamp:            time.Now().UTC(),
			InputTokens:          output.Usage.InputTokens,
			OutputTokens:         output.Usage.OutputTokens,
			CacheReadInputTokens: output.Usage.CacheReadInputTokens,
			CacheCreationTokens:  output.Usage.CacheCreationInputTokens,
			CostUSD:              output.TotalCostUSD,
			StopReason:           output.StopReason,
			Sandbox:              output.ActualSandbox,
			SubAgent:             subAgent,
		}); err != nil {
			logger.Runner.Warn("append turn usage", "task", task.ID, "error", err)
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

		if output.IsError {
			// If the error is a stale session ("No conversation found"),
			// drop the session and retry with the original prompt instead
			// of failing permanently.
			combinedErr := output.Result + " " + string(rawStdout)
			if sessionID != "" && strings.Contains(combinedErr, "No conversation found") {
				logger.Runner.Warn("session not found, retrying without session",
					"task", taskID, "session", sessionID)
				_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

					"result": "Session expired or lost. Retrying with fresh session...",
				})
				sessionID = ""
				prompt = task.Prompt
				continue
			}
			category := classifyFailure(nil, true, output.Result)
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

// SyncWorktrees rebases all task worktrees onto the latest default branch
// without merging. On success the task is restored to prevStatus. If
// conflicts cannot be automatically resolved after retries, the task remains
// in_progress and Run() is invoked so the agent can resolve them
// interactively; the task returns to prevStatus only after the agent finishes.
func (r *Runner) SyncWorktrees(taskID uuid.UUID, sessionID string, prevStatus store.TaskStatus) {
	// Stop the per-task worker before rebasing — the worker holds bind mounts
	// to the worktree. It will be auto-recreated on the next Launch() call.
	r.StopTaskWorker(taskID)

	bgCtx := r.shutdownCtx
	testStateInvalidated := false

	statusSet := false
	defer func() {
		if p := recover(); p != nil {
			logger.Runner.Error("sync panic", "task", taskID, "panic", p)
		}
		if !statusSet {
			// Use ForceUpdateTaskStatus because this recovery path may need
			// transitions not in the normal state machine (e.g. failed → waiting).
			restoreStatus := prevStatus
			if restoreStatus == store.TaskStatusFailed {
				restoreStatus = store.TaskStatusWaiting
			}
			_ = r.taskStore(taskID).ForceUpdateTaskStatus(bgCtx, taskID, restoreStatus)

			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeStateChange,

				store.NewStateChangeData(store.TaskStatusInProgress, restoreStatus, store.TriggerSystem, nil))
		}
	}()

	task, err := r.taskStore(taskID).GetTask(bgCtx, taskID)
	if err != nil {
		logger.Runner.Error("sync: get task", "task", taskID, "error", err)
		return
	}

	timeout := time.Duration(task.Timeout) * time.Minute
	if timeout <= 0 {
		timeout = constants.DefaultTaskTimeout
	}
	ctx, cancel := context.WithTimeout(bgCtx, timeout)
	defer cancel()

	_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

		"result": "Syncing worktrees with latest changes on default branch...",
	})

	for repoPath, worktreePath := range task.WorktreePaths {
		if _, statErr := os.Stat(worktreePath); statErr != nil {
			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

				"result": fmt.Sprintf("Skipping %s — worktree no longer exists on disk.", filepath.Base(repoPath)),
			})
			continue
		}
		if !gitutil.IsGitRepo(repoPath) {
			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

				"result": fmt.Sprintf("Skipping %s — not a git repository, cannot sync.", filepath.Base(repoPath)),
			})
			continue
		}

		// Fetch from remote so CommitsBehind operates on up-to-date refs.
		if fetchErr := gitutil.FetchOrigin(repoPath); fetchErr != nil {
			logger.Runner.Warn("sync: git fetch failed, continuing with local refs",
				"task", taskID, "repo", repoPath, "error", fetchErr)
		}

		defBranch, err := gitutil.DefaultBranch(repoPath)
		if err != nil {
			statusSet = true
			r.failSync(bgCtx, taskID, sessionID, task.Turns,
				fmt.Sprintf("defaultBranch for %s: %v", filepath.Base(repoPath), err))
			return
		}

		n, behindErr := gitutil.CommitsBehind(repoPath, worktreePath)
		if behindErr != nil {
			logger.Runner.Warn("CommitsBehind failed, skipping rebase", "task", taskID, "repo", filepath.Base(repoPath), "error", behindErr)
		}
		if n == 0 {
			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

				"result": fmt.Sprintf("%s is already up to date with %s.", filepath.Base(repoPath), defBranch),
			})
			continue
		}

		_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

			"result": fmt.Sprintf("Rebasing %s onto %s (%d new commit(s))...", filepath.Base(repoPath), defBranch, n),
		})

		stashed := gitutil.StashIfDirty(worktreePath)

		var rebaseErr error
		conflictDetected := false
		for attempt := 1; attempt <= constants.MaxRebaseRetries; attempt++ {
			rebaseErr = gitutil.RebaseOntoDefault(repoPath, worktreePath)
			if rebaseErr == nil {
				break
			}
			if !isConflictError(rebaseErr) {
				// Non-conflict git error (e.g. invalid ref, detached HEAD):
				// bail out immediately without retrying.
				break
			}
			conflictDetected = true
			if attempt == constants.MaxRebaseRetries {
				break
			}
			logger.Runner.Warn("sync rebase conflict, invoking resolver",
				"task", taskID, "repo", repoPath, "attempt", attempt)
			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

				"result": fmt.Sprintf("Conflict in %s — running resolver (attempt %d/%d)...",
					filepath.Base(repoPath), attempt, constants.MaxRebaseRetries),
			})
			if resolveErr := r.resolveConflicts(ctx, taskID, repoPath, worktreePath, sessionID, defBranch, ConflictResolverTriggerSync, attempt, constants.MaxRebaseRetries); resolveErr != nil {
				rebaseErr = fmt.Errorf("conflict resolution failed: %w", resolveErr)
				break
			}
		}

		var stashPopErr error
		if stashed {
			if rebaseErr == nil {
				// Rebase succeeded — try to restore stashed changes on top.
				stashPopErr = gitutil.StashPop(worktreePath)
			} else {
				// Rebase failed/aborted — try to restore stashed changes.
				// The branch may have been modified by the conflict resolver,
				// so the pop can fail even though the rebase was aborted.
				stashPopErr = gitutil.StashPop(worktreePath)
				if stashPopErr != nil {
					logger.Runner.Error("sync: stash pop failed after aborted rebase",
						"task", taskID, "repo", repoPath, "error", stashPopErr)
				}
			}
		}

		if rebaseErr != nil {
			statusSet = true
			if !conflictDetected {
				// Non-conflict git error: fail the task so the user can see
				// what went wrong (e.g. invalid ref, detached HEAD).
				msg := fmt.Sprintf("rebase in %s: %v", filepath.Base(worktreePath), rebaseErr)
				if stashPopErr != nil {
					msg += "; uncommitted changes are saved in git stash"
				}
				r.failSync(bgCtx, taskID, sessionID, task.Turns, msg)
				return
			}
			// Conflict (or failed conflict resolution): keep the task
			// in_progress and hand off to the agent so it can resolve
			// interactively. The rebase was aborted by RebaseOntoDefault, so
			// the worktree is clean on the task branch.
			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

				"result": fmt.Sprintf(
					"Sync conflict in %s could not be automatically resolved — "+
						"handing off to agent for interactive resolution.",
					filepath.Base(repoPath),
				),
			})
			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]any{

				"phase":        "conflict_resolver",
				"status":       "handoff",
				"trigger":      string(ConflictResolverTriggerSync),
				"repo":         filepath.Base(repoPath),
				"attempt":      constants.MaxRebaseRetries,
				"max_attempts": constants.MaxRebaseRetries,
				"result":       fmt.Sprintf("Automatic conflict resolver exhausted retries for %s. Handing off to the main agent for interactive resolution.", filepath.Base(repoPath)),
			})
			if !testStateInvalidated {
				_ = r.taskStore(taskID).UpdateTaskTestRun(bgCtx, taskID, false, "")

			}
			conflictPrompt := fmt.Sprintf(
				"Syncing your worktree with the latest %s branch failed due to conflicting "+
					"changes in %s. The rebase was aborted and the worktree is back to its "+
					"pre-sync state.\n\n"+
					"Please incorporate the upstream changes:\n"+
					"1. Run `git log HEAD..%s` to see what changed upstream\n"+
					"2. Run `git diff HEAD..%s -- .` to inspect the upstream diff\n"+
					"3. Update your code to be compatible with those upstream changes\n"+
					"4. Commit the updated changes\n\n"+
					"Once your changes are committed and compatible, the sync will be retried.",
				defBranch, filepath.Base(worktreePath), defBranch, defBranch,
			)
			if stashPopErr != nil {
				conflictPrompt += fmt.Sprintf(
					"\n\nIMPORTANT: You had uncommitted changes before the sync that could not " +
						"be automatically restored. They are saved in the git stash.\n" +
						"After resolving the conflict above:\n" +
						"1. Run `git stash show -p` to see what was stashed\n" +
						"2. Run `git stash pop` to restore the uncommitted changes\n" +
						"3. Resolve any conflicts from the stash pop\n" +
						"Do NOT discard the stash — it contains your work in progress.",
				)
			}
			r.Run(taskID, conflictPrompt, sessionID, false)
			return
		}

		// Rebase succeeded but stash pop failed: the uncommitted changes
		// conflict with the rebased state. The stash entry is preserved.
		// Hand off to the agent to integrate those changes manually.
		if stashPopErr != nil {
			statusSet = true
			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

				"result": fmt.Sprintf(
					"Rebase of %s succeeded, but restoring uncommitted changes failed "+
						"(they conflict with the rebased code). The changes are saved in "+
						"`git stash list`. Handing off to agent to re-apply them.",
					filepath.Base(repoPath)),
			})
			if !testStateInvalidated {
				_ = r.taskStore(taskID).UpdateTaskTestRun(bgCtx, taskID, false, "")

			}
			stashPrompt := fmt.Sprintf(
				"The worktree %s was successfully rebased onto %s, but your "+
					"uncommitted changes could not be automatically restored because "+
					"they conflict with the rebased code.\n\n"+
					"Your uncommitted work is saved in the git stash. Please:\n"+
					"1. Run `git stash show -p` to see what was stashed\n"+
					"2. Run `git stash pop` to attempt restoring (may produce conflicts)\n"+
					"3. Resolve any conflicts, ensuring your changes work with the updated code\n"+
					"4. Commit the result\n\n"+
					"Do NOT discard the stash — it contains your work in progress.",
				filepath.Base(worktreePath), defBranch,
			)
			r.Run(taskID, stashPrompt, sessionID, false)
			return
		}

		_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

			"result": fmt.Sprintf("Successfully synced %s with %s.", filepath.Base(repoPath), defBranch),
		})
		if !testStateInvalidated && conflictDetected {
			_ = r.taskStore(taskID).UpdateTaskTestRun(bgCtx, taskID, false, "")

			testStateInvalidated = true
		}
	}

	statusSet = true
	// After a successful sync, restore to prevStatus — except when the task
	// was failed: putting it back to failed would be nonsensical (and can
	// cause retry loops). Restore failed tasks to waiting instead.
	// Use ForceUpdateTaskStatus because this may need transitions not in the
	// normal state machine (e.g. the task was force-moved to in_progress for sync).
	restoreStatus := prevStatus
	if restoreStatus == store.TaskStatusFailed {
		restoreStatus = store.TaskStatusWaiting
	}
	_ = r.taskStore(taskID).ForceUpdateTaskStatus(bgCtx, taskID, restoreStatus)

	_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeStateChange,

		store.NewStateChangeData(store.TaskStatusInProgress, restoreStatus, store.TriggerSystem, nil))
	_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

		"result": "Sync complete. Worktrees are up to date with the default branch.",
	})
	logger.Runner.Info("sync completed", "task", taskID)
}

// failSync transitions a task to "failed" after a sync error.
func (r *Runner) failSync(ctx context.Context, taskID uuid.UUID, sessionID string, turns int, msg string) {
	logger.Runner.Error("sync failed", "task", taskID, "error", msg)
	_ = r.taskStore(taskID).InsertEvent(ctx, taskID, store.EventTypeError, map[string]string{"error": msg})

	_ = r.taskStore(taskID).UpdateTaskStatus(ctx, taskID, store.TaskStatusFailed)

	_ = r.taskStore(taskID).SetTaskFailureCategory(ctx, taskID, store.FailureCategorySyncError)

	_ = r.taskStore(taskID).InsertEvent(ctx, taskID, store.EventTypeStateChange,

		store.NewStateChangeData(store.TaskStatusInProgress, store.TaskStatusFailed, store.TriggerSystem, nil))
	_ = r.taskStore(taskID).UpdateTaskResult(ctx, taskID, "Sync failed: "+msg, sessionID, "sync_failed", turns)

}

// parseTestVerdict extracts "pass" or "fail" from a test agent's result text.
// Returns "" if no clear verdict is found.
//
// Detection strategy (in priority order):
//  1. User-defined customFail patterns (immediate fail on match).
//  2. User-defined customPass patterns (immediate pass on match).
//  3. Explicit markdown bold markers (**PASS** or **FAIL**) anywhere in the text.
//  4. The last non-empty line ends with the verdict word, after stripping common
//     trailing punctuation (handles "PASS.", "Result: PASS", etc.).
func parseTestVerdict(result string, customPass, customFail []string) string {
	upper := strings.ToUpper(result)

	// Highest confidence: explicit markdown bold markers.
	if strings.Contains(upper, "**PASS**") {
		return "pass"
	}
	if strings.Contains(upper, "**FAIL**") {
		return "fail"
	}

	// Scan lines from the end, stripping trailing punctuation, and check
	// whether the line contains an explicit labeled verdict or ends with a
	// verdict word. Check a small tail window so trailing status text does not
	// hide a valid verdict.
	lines := strings.Split(upper, "\n")
	maxTailLines := constants.MaxTailLines
	seen := 0
	for _, line := range slices.Backward(lines) {
		line := strings.TrimRight(strings.TrimSpace(line), ".*!?:;,-")
		if line == "" {
			continue
		}

		seen++
		if seen > maxTailLines {
			break
		}

		if verdict := parseTestVerdictFromLine(line); verdict != "" {
			return verdict
		}

		// Legacy compatibility with the older "ends-with PASS/FAIL" logic.
		if strings.HasSuffix(line, "PASS") {
			return "pass"
		}
		if strings.HasSuffix(line, "FAIL") {
			return "fail"
		}
	}

	// Broader content scan for common test runner passing summaries when
	// neither explicit markers nor tail-line heuristics found a verdict.
	if v := inferPassFromContent(result, customPass, customFail); v != "" {
		return v
	}

	return ""
}

// buildTestFailureFeedback wraps the test agent's result text into a
// structured feedback message for the implementation agent to address.
func buildTestFailureFeedback(result string) string {
	result = strings.TrimSpace(result)
	if result == "" {
		result = "The test agent did not provide detailed failure output."
	}
	return "Automated test verification failed. Address the following issues before continuing:\n\n" + result
}

// inferPassFromContent scans the full test output for common test runner
// success patterns that don't use the explicit PASS/FAIL vocabulary.
// customFail patterns are checked first (immediate fail); customPass patterns
// are checked next (immediate pass); then built-in heuristics follow.
// Returns "pass" if a passing pattern is found and no non-zero failure count
// is detected, otherwise "".
func inferPassFromContent(result string, customPass, customFail []string) string {
	// User-defined patterns take priority.
	for _, p := range customFail {
		if re, err := regexp.Compile(p); err == nil && re.MatchString(result) {
			return "fail"
		}
	}
	for _, p := range customPass {
		if re, err := regexp.Compile(p); err == nil && re.MatchString(result) {
			return "pass"
		}
	}

	// If a non-zero number of failures is mentioned, don't infer pass.
	if failureInContentPattern.MatchString(result) {
		return ""
	}
	// "N passing" — Mocha/Jest style.
	if xPassingPattern.MatchString(result) {
		return "pass"
	}
	// "all tests passed", "all 5 checks passed", etc.
	if allPassedPattern.MatchString(result) {
		return "pass"
	}
	// Go test: "ok  github.com/..." at start of line.
	if goTestOKPattern.MatchString(result) {
		return "pass"
	}
	// Maven/Gradle: "BUILD SUCCESS".
	if buildSuccessPattern.MatchString(result) {
		return "pass"
	}
	// Pytest/RSpec: "N passed", "N tests passed", "N examples passed".
	if nPassedPattern.MatchString(result) {
		return "pass"
	}
	// Informal pass indicators: "all green", "passes succeed", etc.
	if allGreenPattern.MatchString(result) {
		return "pass"
	}
	if succeedPattern.MatchString(result) {
		return "pass"
	}

	// LLM-style verdict inference: the test agent concluded everything is
	// fine but forgot to emit the **PASS** marker.
	if !llmFailureGuardPattern.MatchString(result) {
		if satisfiesRequirementsPattern.MatchString(result) ||
			allRequirementsMetPattern.MatchString(result) ||
			noChangesNeededPattern.MatchString(result) ||
			correctAsWrittenPattern.MatchString(result) {
			return "pass"
		}
	}

	return ""
}

// parseTestVerdictFromLine checks a single uppercase line for a labeled verdict
// pattern (e.g. "Result: PASS") or a trailing verdict word (e.g. "...PASS").
// Returns "pass", "fail", or "" if no verdict is detected.
func parseTestVerdictFromLine(line string) string {
	if m := verdictLabelPattern.FindStringSubmatch(line); m != nil {
		return verdictTokenToValue(m[1])
	}

	words := strings.FieldsFunc(line, func(r rune) bool {
		return (r < 'A' || r > 'Z') && (r < '0' || r > '9')
	})
	if len(words) == 0 {
		return ""
	}

	// Check negation before default token matching.
	if negatedPassPattern.MatchString(line) {
		return "fail"
	}

	last := words[len(words)-1]
	return verdictTokenToValue(last)
}

// verdictTokenToValue maps uppercase verdict tokens (PASS, PASSED, FAIL, etc.)
// to their normalized values ("pass" or "fail"). Returns "" for unrecognized tokens.
func verdictTokenToValue(token string) string {
	switch strings.ToUpper(token) {
	case "PASS", "PASSED", "PASSING":
		return "pass"
	case "FAIL", "FAILS", "FAILED", "FAILING", "FAILURE", "FAILURES":
		return "fail"
	default:
		return ""
	}
}
