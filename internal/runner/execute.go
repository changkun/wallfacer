// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/flow"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// tryAutoRetry checks whether the task should be automatically retried given
// the failure category. It returns true and resets the task to backlog when:
//   - the per-category budget is > 0, AND
//   - the total auto-retry count is < constants.MaxAutoRetries.
//
// The caller leaves the task alone when it returns true.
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

// taskRun is one execution of a task: from its start until the task waits, is
// over, or goes back to the backlog.
type taskRun struct {
	taskRecord
	r       *Runner
	task    *store.Task // as it was at the start
	env     store.ExecutionEnvironment
	flow    flow.Flow
	testing bool // the run verifies the work of an earlier one

	prompt  string // of the next turn; empty to go on after a cut
	fresh   string // for an agent that does not know the conversation
	session string // the conversation to go on with
	turns   int

	worktrees map[string]string
	boardDir  string // where the board is described to the agent; empty without one
	siblings  map[string]map[string]string
}

// Run executes a task that is in progress and returns when it is not any more.
// The prompt is what the run was started for: the task itself, the user's
// feedback, or a test to run. With a session the agent goes on in it.
//
// A task without a flow of its own takes turns with one agent until it has an
// answer, and then waits for review. The steps of another flow run one after
// the other, and an agentic flow runs in this process; both end in done.
func (r *Runner) Run(taskID uuid.UUID, prompt, sessionID string, resumedFromWaiting bool) {
	t := r.record(taskID)
	if resumedFromWaiting {
		t.endWaiting()
	}
	// Whatever happens, the task does not stay in progress without a run.
	defer func() {
		if p := recover(); p != nil {
			r.failTask(t, failure{err: fmt.Errorf("the run broke down: %v", p)})
		}
	}()

	run, err := r.newTaskRun(t, prompt, sessionID)
	if err != nil {
		r.failTask(t, failure{err: err})
		return
	}
	ctx, cancel := context.WithTimeout(r.shutdownCtx, taskTimeout(run.task))
	defer cancel()

	switch {
	case run.inProcess():
		run.runInProcess(ctx)
	case run.flow.Slug != "implement":
		run.runSteps(ctx)
	default:
		run.takeTurns(ctx)
	}
}

// newTaskRun reads the task and records what it runs with.
func (r *Runner) newTaskRun(t taskRecord, prompt, sessionID string) (*taskRun, error) {
	task, err := t.read()
	if err != nil {
		return nil, err
	}
	flows := r.flows.get()
	f, ok := flows.Get(flows.ResolveForTask(task))
	if !ok {
		return nil, fmt.Errorf("unknown flow %q", task.FlowID)
	}
	run := &taskRun{
		taskRecord: t, r: r, task: task, flow: f, testing: task.IsTestRun,
		env:    r.captureExecutionEnvironment(*task),
		prompt: prompt, fresh: prompt, session: sessionID, turns: task.Turns,
	}
	t.check("the environment", t.store.UpdateTaskEnvironment(t.ctx, t.id, run.env))
	// An agent that starts over, or one without sessions, has to be told the
	// whole task again and what this run was started for. A test says all of
	// it by itself.
	if !run.testing && prompt != task.Prompt {
		run.fresh = task.Prompt + "\n\n" + prompt
	}
	return run, nil
}

// taskTimeout is how long a run or a commit of the task may take.
func taskTimeout(task *store.Task) time.Duration {
	if task.Timeout <= 0 {
		return constants.DefaultTaskTimeout
	}
	return time.Duration(task.Timeout) * time.Minute
}

// inProcess reports whether agents of this process do the work: those of an
// agentic flow, or the one of a harness that has no command of its own. A test
// of such a task needs turns, and runs on another harness.
func (x *taskRun) inProcess() bool {
	return x.flow.Agentic || !x.testing && x.flow.Slug == "implement" && harness.InProcess(x.r.sandboxForTask(x.task))
}

// runSteps runs a flow with a fixed sequence of agents.
//
// The steps work in the folders of the workspace themselves, and nothing is
// committed. That is a gap in this kind of flow.
func (x *taskRun) runSteps(ctx context.Context) {
	if err := x.r.flowEngine.Execute(ctx, x.flow, x.task); err != nil {
		x.r.failTask(x.taskRecord, failure{err: err})
		return
	}
	_ = x.moveAlong(store.TaskStatusWaiting, store.TaskStatusCommitting, store.TaskStatusDone) // logged
}

// takeTurns runs the task's agent until it has an answer or fails.
func (x *taskRun) takeTurns(ctx context.Context) {
	if !x.testing {
		// A summary of the work so far, while it goes on.
		overseen, stop := context.WithCancel(ctx)
		defer stop()
		x.r.taskBackground("oversight watch", x.id, func() { x.r.periodicOversightWorker(overseen, x.id) })
	}
	if err := x.prepareWorktrees(); err != nil {
		x.r.failTask(x.taskRecord, failure{
			err: err, category: store.FailureCategoryWorktree, session: x.session, noRetry: true,
			keep: x.testing && x.task.Result != nil,
		})
		return
	}
	defer func() {
		if x.boardDir != "" {
			_ = os.RemoveAll(x.boardDir) // a copy in the temporary folder
		}
	}()
	for x.turn(ctx) {
	}
}

// prepareWorktrees gives the task a worktree for every folder of its
// workspace. Those of an earlier run are kept when they are in order.
func (x *taskRun) prepareWorktrees() error {
	x.worktrees = x.task.WorktreePaths
	ready := len(x.worktrees) > 0
	for repo, worktree := range x.worktrees {
		if err := checkWorktree(repo, worktree); err != nil {
			logger.Runner.Warn("worktree needs repair", "task", x.id, "error", err)
			ready = false
		}
	}
	if ready {
		return nil
	}
	defer x.span("worktree_setup", "worktree_setup")()
	// A retry counts its turns from zero and may begin again at the head of
	// the repository; a task that goes on must find its work.
	worktrees, branch, err := x.r.ensureTaskWorktrees(x.id, x.task.WorktreePaths, x.task.BranchName, x.task.Turns == 0)
	if err != nil {
		return err
	}
	x.worktrees = worktrees
	return x.store.UpdateTaskWorktrees(x.ctx, x.id, worktrees, branch)
}

// turn runs the agent once and reports whether it has to go on.
func (x *taskRun) turn(ctx context.Context) (goOn bool) {
	x.turns++
	logger.Runner.Info("turn", "task", x.id, "turn", x.turns, "session", x.session)
	res, err := x.launch(ctx)
	if x.session != "" && (errors.Is(err, errSessionLost) || errors.Is(err, errEmptyOutput)) {
		x.keepOutput(res)
		x.startOver(err)
		return true
	}
	x.keepOutput(res)
	// A failure that the agent reported is an answer as well.
	_, reported := errors.AsType[*agentError](err)
	answered := err == nil || reported
	if answered {
		x.keepAnswer(res.Output)
	}
	if err := x.keepCommits(x.turns); err != nil {
		x.r.failTask(x.taskRecord, commitHistoryFailure(err))
		return false
	}
	// The verdict of a finished test counts, whatever it cost.
	verdict := x.testing && err == nil && !cut(res.Output)
	if answered && !verdict {
		if spent := x.overBudget(); spent != "" {
			x.pauseForBudget(spent)
			return false
		}
	}
	if err != nil {
		x.fail(res, err)
		return false
	}
	return x.next(res.Output)
}

// launch runs the agent for the current turn.
func (x *taskRun) launch(ctx context.Context) (*agentResult, error) {
	role, label := agents.Implementation, "implementation_"+strconv.Itoa(x.turns)
	if x.testing {
		role, label = agents.Testing, "test_"+strconv.Itoa(x.turns)
	}
	board := x.describeBoard()
	defer x.span("agent_turn", label)()
	return x.r.runTaskAgent(ctx, role, x.task, x.prompt, runAgentOpts{
		Session: x.session, Fresh: x.fresh, Model: x.task.EffectiveModel(), Turn: x.turns,
		Worktrees: x.worktrees, Env: board,
	})
}

// describeBoard writes the current board to a file for the agent. The agent
// can do without, so a board that cannot be written is only logged.
func (x *taskRun) describeBoard() map[string]string {
	defer x.span("board_context", "board_context_"+strconv.Itoa(x.turns))()
	data, siblings, err := x.r.generateBoardContextAndMounts(x.id, x.task.MountWorktrees)
	switch {
	case err != nil:
	case x.boardDir == "":
		x.boardDir, err = writeBoardDir(data, x.r.tmpDir)
	default:
		err = os.WriteFile(filepath.Join(x.boardDir, "board.json"), data, 0o644)
	}
	if err != nil {
		logger.Runner.Warn("describe the board", "task", x.id, "error", err)
	} else {
		x.siblings = siblings
	}
	return boardEnv(x.boardDir, x.siblings)
}

// keepOutput stores what the agent printed.
func (x *taskRun) keepOutput(res *agentResult) {
	if res == nil {
		return // no process ran
	}
	x.saveTurn(x.turns, res, nil)
}

// keepCommits records the commits that the agent made up to a turn, also when
// the time of the run is up.
func (x *taskRun) keepCommits(turn int) error {
	return x.r.captureTaskCommits(x.ctx, x.id, turn, x.worktrees)
}

// keepAnswer stores the agent's answer, with the session it can be resumed in.
// A test leaves the answer and the session of the work that it verifies.
func (x *taskRun) keepAnswer(out *agentOutput) {
	x.event(store.EventTypeOutput, map[string]string{
		"result": out.Result, "stop_reason": out.StopReason, "session_id": out.SessionID,
	})
	if out.SessionID != "" {
		x.session = out.SessionID
	}
	if x.testing {
		x.setTurns(x.turns)
	} else {
		x.setResult(out.Result, x.session, out.StopReason, x.turns)
	}
	// The harness may have chosen the model itself.
	if out.ObservedModel != "" && out.ObservedModel != x.env.ModelName {
		x.env.ModelName = out.ObservedModel
		x.check("the environment", x.store.UpdateTaskEnvironment(x.ctx, x.id, x.env))
	}
}

// startOver drops a conversation that the agent cannot go on with.
func (x *taskRun) startOver(why error) {
	logger.Runner.Warn("the agent starts over without its session", "task", x.id, "session", x.session, "error", why)
	if errors.Is(why, errSessionLost) {
		x.note("Session expired or lost. Retrying with fresh session...")
	} else {
		x.note("Session resume failed (empty output). Retrying with fresh session...")
	}
	x.session, x.prompt = "", x.fresh
}

// overBudget returns what the task has spent beyond the limit that its user
// set, or "" while it is within.
func (x *taskRun) overBudget() string {
	task, err := x.read()
	if err != nil {
		return ""
	}
	u := task.Usage
	input := u.InputTokens + u.CacheReadInputTokens + u.CacheCreationTokens
	switch {
	case task.MaxCostUSD > 0 && u.CostUSD >= task.MaxCostUSD:
		return fmt.Sprintf("cost budget exceeded: $%.4f of $%.4f", u.CostUSD, task.MaxCostUSD)
	case task.MaxInputTokens > 0 && input >= task.MaxInputTokens:
		return fmt.Sprintf("token budget exceeded: %d of %d input tokens", input, task.MaxInputTokens)
	default:
		return ""
	}
}

// pauseForBudget hands the task to its user, who can raise the limit.
func (x *taskRun) pauseForBudget(spent string) {
	x.check("the failure category", x.store.SetTaskFailureCategory(x.ctx, x.id, store.FailureCategoryBudget))
	x.event(store.EventTypeSystem, map[string]any{"message": spent, "budget_exceeded": true})
	if x.testing {
		x.dropTest()
		return
	}
	x.wait()
}

// wait hands the task to its user, with a summary of what was done.
func (x *taskRun) wait() {
	x.r.GenerateOversightBackground(x.id)
	if x.move(store.TaskStatusWaiting, store.TriggerSystem) == nil {
		x.beginWaiting()
	}
}

// fail ends a run whose agent did not come to an end by itself.
func (x *taskRun) fail(res *agentResult, err error) {
	if x.testing {
		x.failTest(err)
		return
	}
	f := failure{err: err, session: x.session, turns: x.turns}
	if res != nil && res.Output != nil {
		f.stop = res.Output.StopReason
		if f.session == "" {
			// A run that was cut off can still be resumed.
			f.session = res.Output.SessionID
		}
	}
	x.r.failTask(x.taskRecord, f)
}

// cut reports whether the agent stopped at a limit on one answer, and so has
// more to say.
func cut(out *agentOutput) bool {
	return out.StopReason == "max_tokens" || out.StopReason == "pause_turn"
}

// next decides what follows an answer, and reports whether the agent has to go
// on.
func (x *taskRun) next(out *agentOutput) (goOn bool) {
	if cut(out) {
		if out.StopReason == "max_tokens" {
			x.r.notifyStopReason(x.id, out.StopReason)
		}
		logger.Runner.Info("auto-continuing", "task", x.id, "stop_reason", out.StopReason)
		x.prompt = ""
		return true
	}
	if x.testing {
		x.finishTest(out.Result)
		return false
	}
	if out.StopReason == "end_turn" {
		x.note("Task complete — awaiting review.")
	}
	x.wait()
	return false
}
