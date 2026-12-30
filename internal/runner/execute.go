// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/flow"
	"latere.ai/x/wallfacer/internal/hookfile"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gittree"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// taskRun is one execution of a task: from its start until the task waits, is
// over, or goes back to the backlog.
type taskRun struct {
	taskRecord
	r      *Runner
	task   *store.Task // as it was at the start
	flow   flow.Flow
	hooks  bool         // the run is only for the hooks of work that an earlier one has done
	again  string       // the hook that runs whatever it has come to before, see [hooks.Hook.Of]
	review hooks.Method // how the work is reviewed, in a run for that and no other hook, and of a part
	passed bool         // the work of a part is what was asked for

	first, others briefing
	named         agentsession.Instructions // of the tasks and specs that what they are told names

	given  []store.Message // to the agents, at the start of the run
	meter  *meter          // of the agents that work
	mail   *mail           // nil for the hooks, which have nothing to say to other tasks
	goesOn bool            // messages came during the run, and the task did not stop

	worktrees map[string]string
	scratch   string // the empty folder of the agents that ask for none

	mu      sync.Mutex // guards what follows, because the steps of a stage work at the same time
	workers map[string]*worker
	working int // how many of them have a turn
	turns   int
	env     store.ExecutionEnvironment
	session string // the conversation that the task goes on with
	result  string // the last answer
	stop    string // why the last turn ended
	aside   bool   // the run is about something else than the work, until files change
	before  *trees // the files as they were when it became so
	shows   shows  // what the agents show for the requirements
	history error  // the commits could not be recorded
	broken  error  // why the run broke off, see brokeOff
}

// Run works on a task that is in progress until it is not any more. The agents of its
// workflow are told the task or, when they have worked on it before, what was said to the
// task since. What is said while they work starts the next run. When they have come to an
// answer, the task waits for its person.
func (r *Runner) Run(taskID uuid.UUID) {
	t := r.record(taskID)
	for again := true; again; {
		again = r.runOnce(t)
	}
	r.mergeParts(taskID) // what has passed while its agent worked
}

// RunHooks runs the hooks for the moment done on the work of a task in progress, whose agents
// have finished before. What follows from them is the same as after a turn. The hook again, by
// its [hooks.Hook.Of], also runs when it is known what it comes to on these files.
func (r *Runner) RunHooks(taskID uuid.UUID, again string) {
	r.runHooks(taskID, func(x *taskRun) { x.again = again })
}

// RunReview has other agents review the work of a task in progress, whose agents have finished
// before. What follows is the same as for its hooks.
func (r *Runner) RunReview(taskID uuid.UUID, method hooks.Method) {
	r.runHooks(taskID, func(x *taskRun) { x.review = method })
}

func (r *Runner) runHooks(taskID uuid.UUID, which func(*taskRun)) {
	t := r.record(taskID)
	task, err := t.read()
	if err != nil {
		t.check("the hooks of a task", err)
		return
	}
	x := r.emptyRun(t, task)
	x.hooks = true
	which(x)
	x.work(r.shutdownCtx)
	if x.goesOn || r.wake(t) {
		r.Run(taskID)
	}
}

// runOnce runs the agents of a task until their work is over, and reports
// whether the task goes on with messages that came meanwhile.
func (r *Runner) runOnce(t taskRecord) (goesOn bool) {
	run, err := r.newTaskRun(t)
	if err != nil {
		r.failTask(t, failure{err: err})
		return false
	}
	run.work(r.shutdownCtx)
	// Also when it failed, so that nothing that was said to it is left unread.
	return run.goesOn || r.wake(t)
}

func (x *taskRun) work(ctx context.Context) {
	// Whatever happens, the task does not stay in progress without a run.
	defer func() {
		if p := recover(); p != nil {
			x.r.failTask(x.taskRecord, failure{err: fmt.Errorf("the run broke down: %v", p)})
		}
	}()
	finish, ok := x.setUp(ctx)
	if !ok {
		return
	}
	defer finish()
	if x.hooks {
		x.end("", x.byHooks(ctx))
		return
	}
	answer, err := flow.Execute(ctx, x.flow, x.step)
	aside := x.aside // whoever is asked for evidence works aside as well
	x.settle(answer, err)
	open := false
	if err == nil {
		open, err = x.split(ctx)
	}
	if !open {
		err = x.finish(ctx, err, aside)
	}
	x.end(answer, err)
}

// finish has the work of a run looked at that is finished, unless err is set. A run that was
// aside from the beginning has nothing for the hooks.
func (x *taskRun) finish(ctx context.Context, err error, aside bool) error {
	if err = x.askForEvidence(ctx, err); x.task.IsPart() { // the hooks and the person look at the whole task
		return x.passPart(ctx, err)
	}
	if !aside || !x.aside {
		err = x.atDone(ctx, err)
	}
	x.sayUnchanged(ctx)
	return err
}

// emptyRun is a run that has no agent yet.
func (r *Runner) emptyRun(t taskRecord, task *store.Task) *taskRun {
	x := &taskRun{taskRecord: t, r: r, task: task, turns: task.Turns, meter: &meter{task: t}, workers: map[string]*worker{}}
	if task.SessionID != nil {
		x.session = *task.SessionID
	}
	return x
}

// newTaskRun reads the task and what was said to it, and records what it runs
// with.
func (r *Runner) newTaskRun(t taskRecord) (*taskRun, error) {
	task, err := t.read()
	if err != nil {
		return nil, err
	}
	run := r.emptyRun(t, task)
	run.flow = r.flows.get().For(task.FlowID)
	if task.FlowID != "" && run.flow.Slug != task.FlowID {
		run.note(fmt.Sprintf("The workflow %q no longer exists. A single agent does the work.", task.FlowID))
	}
	if task.Turns == 0 && task.FreshStart {
		run.session, task.SessionID = "", nil // of an attempt that was given up
	}
	run.meter.file = r.folderOf(t.id).budget()
	if run.given, err = t.store.GiveMessages(t.ctx, t.id, task.Turns+1); err != nil {
		return nil, fmt.Errorf("give the agent its messages: %w", err)
	}
	run.aside = task.Result != nil && len(run.given) > 0 && !slices.ContainsFunc(run.given, func(m store.Message) bool { return !m.Aside })
	run.brief(run.given)

	first, err := run.worker(run.flow.Steps[0])
	if err != nil {
		return nil, err
	}
	on, _ := r.runsOn(task, first.role, first.talk)
	r.tellInstead(t, task, on)
	run.env = r.environment(task, on)
	run.setEnvironment(run.env)
	return run, nil
}

// setUp prepares the task's worktrees. It reports false when the task has failed because of
// that. finish cleans up after the run.
func (x *taskRun) setUp(ctx context.Context) (finish func(), ok bool) {
	if err := x.prepareWorktrees(); err != nil {
		x.r.failTask(x.taskRecord, failure{
			err: err, category: store.FailureCategoryWorktree, session: x.session,
			keep: x.hooks && x.task.Result != nil,
		})
		return nil, false
	}
	x.stepsStopped()
	if x.hooks {
		return func() {}, true
	}
	if !x.onlyReads() && !x.makeReady(ctx) {
		return nil, false
	}
	remove, err := x.makeScratch()
	if err != nil {
		x.r.failTask(x.taskRecord, failure{err: err})
		return nil, false
	}
	closeMail := x.openMail(ctx)
	x.openEvidence(ctx)
	x.openParts()
	if x.aside {
		x.before = new(x.shows.begin)
	}
	return func() {
		closeMail()
		remove()
	}, true
}

// prepareWorktrees gives the task a working copy of every folder of its workspace. Those of an
// earlier run are kept when they are in order, and hear what is new in the folders.
func (x *taskRun) prepareWorktrees() error {
	x.worktrees = x.task.WorktreePaths
	ready := len(x.worktrees) > 0
	for repo, worktree := range x.worktrees {
		if (workcopy.Copy{Folder: repo, Dir: worktree}).State() == workcopy.Away {
			ready = false // on purpose
		} else if err := checkWorktree(x.ctx, repo, worktree); err != nil {
			logger.Runner.Warn("worktree needs repair", "task", x.id, "error", err)
			ready = false
		}
	}
	if ready {
		for repo := range x.worktrees {
			if err := x.r.refreshCopy(x.taskRecord, x.task, repo); err != nil { // the work goes on from what the copy has
				logger.Runner.Warn("a working copy is not up to date", "task", x.id, "folder", repo, "error", err)
			}
		}
		return nil
	}
	return x.setUpWorktrees()
}

func (x *taskRun) setUpWorktrees() error {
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

// step has the agent of a step work until it has come to an answer, see [flow.Work].
func (x *taskRun) step(ctx context.Context, step flow.Step, in flow.Input) (flow.Outcome, error) {
	if x.r.isCancelled(x.id) {
		return flow.Outcome{}, fmt.Errorf("%w: %w", flow.ErrEnd, errStopped)
	}
	w, err := x.worker(step)
	if err != nil {
		return flow.Outcome{}, err
	}
	x.mail.handsTo(in.HandsTo)
	prompt, fresh := x.tell(w, step, in)
	out, err := x.untilAnswered(ctx, w, givenBy(in), prompt, fresh)
	if err != nil {
		return flow.Outcome{}, err
	}
	text, _ := splitAnswer(out.Answer)
	x.mu.Lock()
	defer x.mu.Unlock()
	return flow.Outcome{Text: text, SendsBack: w.ended == store.StepNotPassed, Hands: x.mail.handed(), Over: x.aside}, nil
}

// givenBy returns the agent because of which a step is done, if there is one.
func givenBy(in flow.Input) string {
	switch {
	case in.Asked != nil:
		return in.Asked.Agent
	case len(in.Back) > 0:
		return in.Back[0].Agent
	case len(in.Returned) > 0:
		return in.Returned[len(in.Returned)-1].Agent
	}
	return ""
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

// differ reports whether the files are known to be others.
func (t trees) differ(other trees) bool { return t != nil && other != nil && !maps.Equal(t, other) }

// settle stores what the workflow has come to, when another step has ended after the last one.
func (x *taskRun) settle(answer string, err error) {
	_, sentBack := errors.AsType[*flow.NotPassedError](err)
	if !x.aside && x.history == nil && answer != "" && answer != x.result && (err == nil || sentBack) {
		x.setResult(answer, x.session, x.stop, x.turns)
	}
}

// end ends the run, and stores what the task does next.
func (x *taskRun) end(answer string, err error) {
	notPassed, sentBack := errors.AsType[*flow.NotPassedError](err)
	judged, isJudged := errors.AsType[*verdict](err)
	held, isHeld := errors.AsType[*hookfile.Held](err)
	halted, isStuck := errors.AsType[*stuck](err)
	switch {
	case x.history != nil:
		x.r.failTask(x.taskRecord, commitHistoryFailure(x.history))
	case x.broken != nil:
		x.breakOff()
	case sentBack:
		x.notPassed(flow.Answer{Agent: notPassed.Agent, Text: answer})
	case isJudged:
		x.hooksFailed(judged)
	case isHeld:
		x.holdFor(held, hooks.Done)
	case isStuck:
		x.note(halted.note)
		x.waitAfter(x.store.EndNotPassed(x.ctx, x.id, halted.last))
	case err != nil:
		x.r.failTask(x.taskRecord, failure{err: err, session: x.session, turns: x.turns, stop: x.stop})
	default:
		x.wait()
	}
}

// notPassed hands work to its person that an agent has sent back as often as it may.
func (x *taskRun) notPassed(verdict flow.Answer) {
	x.note(fmt.Sprintf("The work still does not pass %s, and the limit of returns is reached. Read its answer, then message the agent.", x.titleOf(verdict.Agent)))
	x.check("that the work does not land", x.store.GiveUpLanding(x.ctx, x.id))
	x.waitAfter(x.store.EndNotPassed(x.ctx, x.id, x.sayNotPassed(verdict)))
}

// wait hands the task to its user, with a summary of what was done. When
// something was said to the task meanwhile, it goes on with that instead.
func (x *taskRun) wait() {
	if x.passed {
		x.waitAfter(x.store.EndPart(x.ctx, x.id))
		return
	}
	x.waitAfter(x.store.EndTurn(x.ctx, x.id, x.r.choicesOf(x.r.homeOf(x.id)).TurnsAlone()))
}

func (x *taskRun) waitAfter(next store.TaskStatus, err error) {
	x.goOnWith(next, err)
	switch {
	case x.goesOn:
	case x.task.IsPart():
		x.leaveCopies(next)
	case !x.hasOpenParts():
		x.r.GenerateOversightBackground(x.id)
	}
}

// leaveCopies removes the working copies of a part that is done. Nobody wants what one that only
// reads has changed there.
func (x *taskRun) leaveCopies(next store.TaskStatus) {
	if next != store.TaskStatusDone {
		return
	}
	task, err := x.read()
	if err != nil {
		x.check("where a part that is done has worked", err)
		return
	}
	x.r.CleanupWorktrees(x.id, task.WorktreePaths, task.BranchName)
}

// goOnWith does what follows after the work of a run ended: another turn, the
// landing of work that was accepted before the agent had to touch it again, or the merge of a part.
func (x *taskRun) goOnWith(next store.TaskStatus, err error) {
	x.check("the end of a turn", err)
	x.goesOn = next == store.TaskStatusInProgress && x.r.shutdownCtx.Err() == nil
	switch {
	case next != store.TaskStatusCommitting:
	case x.task.IsPart():
		x.r.mergeParts(x.task.Part.Lead)
	default:
		x.r.Land(x.id)
	}
}

// brokeOff reports whether the turn was ended before the agent had answered, by a person or
// because the agent hung, and the task goes on.
func (x *taskRun) brokeOff(err error) bool {
	_, silent := errors.AsType[*silentError](err)
	return (silent || errors.Is(err, errStopped)) && x.r.shutdownCtx.Err() == nil && !x.r.isCancelled(x.id)
}

// breakOff hands a task whose turn broke off to its person. What the agents did so far stays.
func (x *taskRun) breakOff() {
	if silent, ok := errors.AsType[*silentError](x.broken); ok {
		x.note(silent.Error())
		x.failsFor(store.FailureCategorySilent)
	} else {
		x.note("The turn was stopped before the agent answered.")
	}
	x.check("that the work does not land", x.store.GiveUpLanding(x.ctx, x.id))
	x.wait()
}
