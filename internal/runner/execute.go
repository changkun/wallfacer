// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/flow"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gittree"
	"latere.ai/x/wallfacer/internal/store"
)

// taskRun is one execution of a task: from its start until the task waits, is
// over, or goes back to the backlog.
type taskRun struct {
	taskRecord
	r       *Runner
	task    *store.Task // as it was at the start
	env     store.ExecutionEnvironment
	on      harness.Pick // what does the work, or the test of it
	flow    flow.Flow
	testing bool // the run verifies the work of an earlier one

	prompt  string // of the next turn; empty to go on after a cut
	fresh   string // for an agent that does not know the conversation
	session string // the conversation to go on with
	turns   int
	goesOn  bool // messages came during the run, and the task did not stop

	given  []store.Message // to the agent, at the start of the run
	mail   *mail           // nil for a test, which has nothing to say to other tasks
	aside  bool            // the run is about something else than the work, until files change
	before trees           // the files at the start of a run aside

	worktrees map[string]string
}

// Run works on a task that is in progress until it is not any more. The agent
// is told the task or, when it has worked on it before, what was said to the task
// since. What is said during a turn starts the next one.
//
// A task without a flow of its own takes turns with one agent until it has an
// answer. The steps of another flow run in their order. Either way the task then
// waits for review. An agentic flow runs in this process and ends in done.
func (r *Runner) Run(taskID uuid.UUID) {
	t := r.record(taskID)
	for again := true; again; {
		again = r.runOnce(t, "")
	}
}

// Test has an agent of its own judge the work of a task. The task then waits
// again, or goes on when its person wrote to it meanwhile.
func (r *Runner) Test(taskID uuid.UUID, prompt string) {
	if r.runOnce(r.record(taskID), prompt) {
		r.Run(taskID)
	}
}

// runOnce runs the agents of a task until their work is over, and reports
// whether the task goes on with messages that came meanwhile. testPrompt is for
// a test; other runs take their prompt from the task.
func (r *Runner) runOnce(t taskRecord, testPrompt string) (goesOn bool) {
	if r.isHeld(t) {
		return false
	}
	run, err := r.newTaskRun(t, testPrompt)
	if err != nil {
		r.failTask(t, failure{err: err})
		return false
	}
	run.work()
	// Also when it failed, so that nothing that was said to it is left unread.
	return run.goesOn || r.wake(t)
}

func (x *taskRun) work() {
	// Whatever happens, the task does not stay in progress without a run.
	defer func() {
		if p := recover(); p != nil {
			x.r.failTask(x.taskRecord, failure{err: fmt.Errorf("the run broke down: %v", p)})
		}
	}()
	ctx, cancel := context.WithTimeout(x.r.shutdownCtx, taskTimeout(x.task))
	defer cancel()

	// Agents that hand work to each other do it as one, and a test has one agent, whatever did
	// the work.
	if x.flow.Slug == "implement" || x.flow.Agentic || x.testing {
		x.takeTurns(ctx)
	} else {
		x.runSteps(ctx)
	}
}

// newTaskRun reads the task and what was said to it, and records what it runs
// with.
func (r *Runner) newTaskRun(t taskRecord, testPrompt string) (*taskRun, error) {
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
		turns: task.Turns,
	}
	if run.testing {
		settings := r.settings()
		run.on, _ = r.computerFor(task).For(choiceFor(settings, agents.Testing, task), needOf(agents.Testing)) // see runAgent
		// Without a session, so that the agent does not go on with the work. A
		// test says all of what it is about by itself.
		run.prompt, run.fresh = testPrompt, testPrompt
		return run, nil
	}
	messages, err := t.store.GiveMessages(t.ctx, t.id, task.Turns+1)
	if err != nil {
		return nil, fmt.Errorf("give the agent its messages: %w", err)
	}
	run.given = messages
	run.aside = task.Result != nil && len(messages) > 0 && !slices.ContainsFunc(messages, func(m store.Message) bool { return !m.Aside })
	run.prompt, run.fresh = promptsFor(task, t.store.FilesOf(t.id), paragraphs(r.tellOfOthers(t), r.tellOfNotes(t, task.NoteID)), messages)
	if task.SessionID != nil && (task.Turns > 0 || !task.FreshStart) {
		run.session = *task.SessionID
	}
	if run.session == "" {
		run.prompt = run.fresh
	}
	run.on = r.worksOn(task, f, run.session != "")
	r.tellInstead(t, task, run.on)
	run.env = r.environment(task, run.on)
	t.check("the environment", t.store.UpdateTaskEnvironment(t.ctx, t.id, run.env))
	return run, nil
}

// taskTimeout is how long a run or a commit of the task may take.
func taskTimeout(task *store.Task) time.Duration {
	if task.Timeout <= 0 {
		return constants.DefaultTaskTimeout
	}
	return time.Duration(task.Timeout) * time.Minute
}

// setUp prepares the task's worktrees and has its work summarized while it goes
// on. It reports false when the task has failed because of that. finish cleans
// up after the run.
func (x *taskRun) setUp(ctx context.Context) (finish func(), ok bool) {
	stop := func() {}
	if !x.testing {
		ctx, stop = context.WithCancel(ctx)
		x.r.taskBackground("oversight watch", x.id, func() { x.r.periodicOversightWorker(ctx, x.id) })
	}
	if err := x.prepareWorktrees(); err != nil {
		stop()
		x.r.failTask(x.taskRecord, failure{
			err: err, category: store.FailureCategoryWorktree, session: x.session,
			keep: x.testing && x.task.Result != nil,
		})
		return nil, false
	}
	if x.testing {
		x.testedOn(x.r.builtOn(ctx, x.id))
		return stop, true
	}
	if x.aside {
		x.before = readTrees(ctx, x.worktrees)
	}
	closeMail := x.openMail(ctx)
	return func() {
		stop()
		closeMail()
	}, true
}

// takeTurns runs the task's agent, or its agentic fleet, until it has an answer or fails.
func (x *taskRun) takeTurns(ctx context.Context) {
	finish, ok := x.setUp(ctx)
	if !ok {
		return
	}
	defer finish()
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
	// A retry counts its turns from zero and may begin again, and so may a task
	// whose work has landed, which has no worktree on record. Any other task that
	// goes on must find its work.
	worktrees, branch, err := x.r.ensureTaskWorktrees(x.id, x.task.WorktreePaths, x.task.BranchName, x.task.Turns == 0 || len(x.task.WorktreePaths) == 0)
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
	if x.mail != nil {
		final := (*agentOutput)(nil)
		if err == nil && !cut(res.Output) {
			final = res.Output
		}
		x.mail.endTurn(ctx, x.turns, final)
	}
	if answered {
		x.keepAnswer(ctx, res.Output)
	}
	if err := x.keepCommits(x.turns); err != nil {
		x.r.failTask(x.taskRecord, commitHistoryFailure(err))
		return false
	}
	if x.wasStopped(err) {
		x.stop(res)
		return false
	}
	// The verdict of a finished test counts, whatever it cost.
	verdict := x.testing && err == nil && !cut(res.Output)
	if answered && !verdict {
		if spent := x.overBudget(); spent != nil {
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
	opts := runAgentOpts{
		Session: x.session, Fresh: x.fresh, On: x.on, Turn: x.turns, Worktrees: x.worktrees,
	}
	x.connect(&opts)
	defer x.span("agent_turn", label)()
	if !x.flow.Agentic || x.testing {
		return x.r.runTaskAgent(ctx, role, x.task, x.prompt, opts)
	}
	told, done := x.watchFleet()
	defer done()
	opts.Fleet, opts.Told = &x.flow, told
	res, err := x.r.runTaskAgent(ctx, role, x.task, x.prompt, opts)
	if err == nil {
		x.keepGraph(res.Graph)
	}
	return res, err
}

// connect tells an agent where the other tasks are described and, unless it tests,
// where it writes to them.
func (x *taskRun) connect(opts *runAgentOpts) {
	defer x.span("board_context", "board_context_"+strconv.Itoa(x.turns))()
	folder := x.r.folderOf(x.id)
	opts.Env = boardEnv(folder, x.writeBoard())
	if x.mail != nil {
		opts.Env["WALLFACER_TASK_DIR"], opts.Writable = string(folder), string(folder)
	}
}

// writeBoard writes the tasks of the workspace as they are now into the folder of
// the task, and returns the worktrees that the agent may read. The agent can do
// without, so a board that cannot be written is only logged.
func (x *taskRun) writeBoard() (siblings map[string]map[string]string) {
	board, siblings, err := x.r.generateBoardContextAndMounts(x.r.homeOf(x.id), x.id, x.task.MountWorktrees)
	if err == nil {
		err = x.r.folderOf(x.id).writeBoard(board)
	}
	if err != nil {
		logger.Runner.Warn("describe the board", "task", x.id, "error", err)
	}
	return siblings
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
	return x.r.captureTaskCommits(x.ctx, x.id, turn)
}

// keepAnswer stores the agent's answer, with the session it can be resumed in.
// A test leaves the answer and the session of the work that it verifies.
func (x *taskRun) keepAnswer(ctx context.Context, out *agentOutput) {
	x.event(store.EventTypeOutput, map[string]string{
		"result": out.Answer, "stop_reason": out.StopReason, "session_id": out.SessionID,
	})
	if out.SessionID != "" {
		x.session = out.SessionID
	}
	if x.testing {
		x.setTurns(x.turns)
		return
	}
	x.keepResult(ctx, out)
	// The harness may have chosen the model itself.
	if out.Model != "" && out.Model != x.env.ModelName {
		x.env.ModelName = out.Model
		x.setEnvironment(x.env)
	}
}

// keepResult stores what the task has come to. What an agent answers to another task
// is not that, unless it has changed files: then nobody has judged the work as it
// is now.
func (x *taskRun) keepResult(ctx context.Context, out *agentOutput) {
	if x.aside && readTrees(ctx, x.worktrees).same(x.before) {
		x.setSession(x.session, x.turns)
	} else {
		if x.aside {
			x.workChanged()
		}
		x.aside = false
		x.setResult(out.Answer, x.session, out.StopReason, x.turns)
	}
	if x.mail == nil || !x.mail.owes() {
		x.messagesRead()
	}
}

// trees are the files of the worktrees of a task, by folder. It is nil when git
// could not read them.
type trees map[string]string

func readTrees(ctx context.Context, worktrees map[string]string) trees {
	t := trees{}
	for folder, worktree := range worktrees {
		tree, err := gittree.Of(ctx, worktree)
		if err != nil {
			logger.Runner.Warn("read the files of a worktree", "worktree", worktree, "error", err)
			return nil
		}
		t[folder] = tree
	}
	return t
}

// same reports whether the files are known to be the same.
func (t trees) same(other trees) bool { return t != nil && other != nil && maps.Equal(t, other) }

// startOver drops a conversation that the agent cannot go on with.
func (x *taskRun) startOver(why error) {
	logger.Runner.Warn("the agent starts over without its session", "task", x.id, "session", x.session, "error", why)
	if errors.Is(why, errSessionLost) {
		x.note("The agent's earlier session no longer exists. It starts again in a new one.")
	} else {
		x.note("The agent gave no answer in its earlier session. It starts again in a new one.")
	}
	x.session, x.prompt = "", x.fresh
}

// overrun is what a task has spent beyond a limit.
type overrun struct {
	text string
	held *store.Held // when the limit is one of the organization
}

// overBudget returns nil while a task is within its limits: those that its user has set, and
// those of the organization.
func (x *taskRun) overBudget() *overrun {
	task, err := x.read()
	if err != nil {
		return nil
	}
	switch {
	case task.CostSpent():
		return &overrun{text: fmt.Sprintf("The cost limit of %s is reached: the task has cost %s.", dollars(task.MaxCostUSD), dollars(task.Usage.CostUSD))}
	case task.TokensSpent():
		return &overrun{text: fmt.Sprintf("The limit of %d input tokens is reached: the task has used %d.", task.MaxInputTokens, task.Usage.AllInputTokens())}
	}
	if held := x.r.heldBy(task); held != nil {
		return &overrun{text: held.Text, held: held}
	}
	return nil
}

// dollars writes an amount to the cent, or finer when it is less than one.
func dollars(v float64) string {
	if v > 0 && v < 0.01 {
		return fmt.Sprintf("$%.4f", v)
	}
	return fmt.Sprintf("$%.2f", v)
}

// pauseForBudget hands the task to its user, who can raise the limit, or ask an owner of the
// organization to.
func (x *taskRun) pauseForBudget(spent *overrun) {
	if spent.held != nil {
		x.hold(*spent.held)
		x.r.GenerateOversightBackground(x.id)
		return
	}
	x.failsFor(store.FailureCategoryBudget)
	x.event(store.EventTypeSystem, map[string]any{"message": spent.text, "budget_exceeded": true})
	if x.testing {
		x.dropTest()
		return
	}
	x.wait()
}

// wait hands the task to its user, with a summary of what was done. When
// something was said to the task meanwhile, it goes on with that instead.
func (x *taskRun) wait() {
	x.end(x.endTurn())
	if !x.goesOn {
		x.r.GenerateOversightBackground(x.id)
	}
}

// endTurn stores that the agent has ended, and returns what the task does next.
func (x *taskRun) endTurn() (store.TaskStatus, error) {
	return x.store.EndTurn(x.ctx, x.id, x.r.choicesOf(x.r.homeOf(x.id)).TurnsAlone())
}

// end does what follows after the work of a run ended: another turn, or the
// landing of work that was accepted before the agent had to touch it again.
func (x *taskRun) end(next store.TaskStatus, err error) {
	x.check("the end of a turn", err)
	x.goesOn = next == store.TaskStatusInProgress && x.r.shutdownCtx.Err() == nil
	if next == store.TaskStatusCommitting {
		x.r.Land(x.id)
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

// wasStopped reports whether a person ended the turn, and not the task.
func (x *taskRun) wasStopped(err error) bool {
	return errors.Is(err, errStopped) && x.r.shutdownCtx.Err() == nil && !x.r.isCancelled(x.id)
}

// stop ends a turn that a person has stopped. What the agent did so far stays.
func (x *taskRun) stop(res *agentResult) {
	x.note("The turn was stopped before the agent had answered.")
	x.check("that the work does not land", x.store.GiveUpLanding(x.ctx, x.id))
	if x.testing {
		x.setTurns(x.turns)
		x.dropTest()
		return
	}
	if res != nil && res.Output != nil && res.Output.SessionID != "" {
		x.session = res.Output.SessionID
	}
	x.setSession(x.session, x.turns)
	if h, ok := harness.Lookup(x.on.Harness); ok && h.Can().Resume && x.session != "" && !x.mail.owes() {
		x.messagesRead() // they are in the conversation that it goes on with
	}
	x.wait()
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
		x.finishTest(out.Answer)
		return false
	}
	x.wait()
	return false
}
