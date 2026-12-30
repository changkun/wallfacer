// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/flow"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/page"
	"latere.ai/x/wallfacer/internal/review"
	"latere.ai/x/wallfacer/internal/store"
)

// worker is one of the agents that work on a task.
type worker struct {
	role   AgentRole
	judges bool               // its answer ends with a verdict
	talk   store.Conversation // that it goes on with; the zero value is a new one
	ended  store.StepOutcome  // how its last turn has ended

	fresh string // what it was told last, for one that does not know the conversation
	told  string // a hash of what it was told about evidence

	knowsNews    bool              // it was given what the run is for
	knowsHanding bool              // it was told how it hands on work
	knows        map[string]string // the answers of others that it was given, by agent
}

// changesFiles reports whether an agent works on the files, rather than on what others have
// done to them.
func (w *worker) changesFiles() bool {
	b := bindingFor(w.role)
	return b.Workspace && !b.ReadsOnly
}

// worker returns the agent of a step, which stays the same for the whole run.
func (x *taskRun) worker(step flow.Step) (*worker, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if w, ok := x.workers[step.AgentSlug]; ok {
		return w, nil
	}
	role, ok := x.r.agents.get().Get(step.AgentSlug)
	if !ok {
		return nil, fmt.Errorf("the agent %q does not exist any more", step.AgentSlug)
	}
	w := &worker{role: role, talk: x.talkOf(role), judges: step.BackTo != "", knows: map[string]string{}}
	x.workers[step.AgentSlug] = w
	return w, nil
}

// talkOf returns the conversation in which an agent has worked on the task before. A task of
// an earlier version has only one, that of the agent which has changed the files.
func (x *taskRun) talkOf(role AgentRole) store.Conversation {
	if talk, ok := x.task.Conversations[role.Slug]; ok {
		return talk
	}
	if len(x.task.Conversations) > 0 || x.task.SessionID == nil || role.Slug != agents.Implementation.Slug {
		return store.Conversation{}
	}
	talk := store.Conversation{ID: *x.task.SessionID}
	if before := x.task.Environment; before != nil && before.Sandbox.IsValid() {
		talk.On, talk.Chosen = before.Sandbox, before.Chosen
	}
	return talk
}

// runsOn returns what an agent runs on, and the conversation that it goes on with there. It
// stays on the harness that has the conversation, also when the settings have changed since,
// until a person chooses something else for it.
func (r *Runner) runsOn(task *store.Task, role AgentRole, talk store.Conversation) (harness.Pick, store.Conversation) {
	computer, chosen, need := r.computerFor(task), choiceFor(r.settings(), role, task), needOf(role, task)
	named := cmp.Or(choiceOfRole(role), ownChoice(task))
	if isSmall(bindingFor(role), task) {
		named = chosen
	}
	if talk.ID != "" && talk.On != "" && talk.Chosen == named {
		if on, err := computer.Stay(talk.On, chosen, need); err == nil {
			return on, talk
		}
	}
	on, _ := computer.For(chosen, need) // see runAgent
	if talk.ID == "" || talk.On != "" && talk.On != on.Harness {
		return on, store.Conversation{Chosen: named}
	}
	talk.On, talk.Chosen = on.Harness, named
	return on, talk
}

// untilAnswered has an agent work until it has come to an answer. It is told the prompt, or
// what is in fresh when it does not know the conversation.
func (x *taskRun) untilAnswered(ctx context.Context, w *worker, from, prompt, fresh string) (*agentOutput, error) {
	for {
		out, err := x.turn(ctx, w, from, prompt, fresh)
		switch {
		case errors.Is(err, errStartsOver):
			prompt = fresh
		case err != nil:
			return nil, err
		case cut(out) && w.goesOn():
			if out.StopReason == "max_tokens" {
				x.r.notifyStopReason(x.id, out.StopReason)
			}
			prompt = ""
		default:
			return out, nil
		}
	}
}

// cut reports whether the agent stopped at a limit on one answer, and so has
// more to say.
func cut(out *agentOutput) bool {
	return out.StopReason == "max_tokens" || out.StopReason == "pause_turn"
}

// goesOn reports whether the agent can go on with its conversation.
func (w *worker) goesOn() bool {
	h, ok := harness.Lookup(w.talk.On)
	return ok && h.Can().Resume && w.talk.ID != ""
}

// errStartsOver is that an agent could not go on with its conversation. The next turn begins
// a new one.
var errStartsOver = errors.New("the agent starts over")

// turn has an agent work once. A step of the same stage may work meanwhile.
func (x *taskRun) turn(ctx context.Context, w *worker, from, prompt, fresh string) (*agentOutput, error) {
	turn, opts, prompt, end := x.begin(w, from, prompt, fresh)
	res, err := x.r.runTaskAgent(ctx, w.role, x.task, prompt, opts)
	end()
	return x.keep(ctx, w, turn, res, err)
}

// begin takes the number of a turn and gathers what its agent works with.
func (x *taskRun) begin(w *worker, from, prompt, fresh string) (turn int, _ runAgentOpts, _ string, end func()) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.turns++
	x.working++
	turn = x.turns
	on, talk := x.r.runsOn(x.task, w.role, w.talk)
	w.talk = talk
	if talk.ID == "" {
		prompt = fresh
	}
	opts := runAgentOpts{
		Name:    "wallfacer-" + w.role.Slug + "-" + x.id.String()[:8],
		Session: talk.ID, Fresh: x.tellOfBudget(fresh, true, turn),
		On: on, Turn: turn, Worktrees: x.worktrees, Meter: x.meter, Scratch: x.scratch,
	}
	if bindingFor(w.role).Workspace {
		x.connect(&opts)
	}
	logger.Runner.Info("turn", "task", x.id, "turn", turn, "agent", w.role.Slug, "session", talk.ID)
	x.stepBegins(store.StepRun{Agent: w.role.Slug, Name: w.role.Title, Turn: turn, From: from})
	// The summary of a task finds the time of a turn by the number in the label.
	return turn, opts, x.tellOfBudget(prompt, talk.ID == "", turn), x.span("agent_turn", "agent_turn_"+strconv.Itoa(turn))
}

// keep stores what a turn has come to, and returns what the agent has said when it has not
// failed.
func (x *taskRun) keep(ctx context.Context, w *worker, turn int, res *agentResult, err error) (*agentOutput, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.working--
	var out *agentOutput
	if res != nil { // a process ran
		x.saveTurn(turn, res, nil)
		out = res.Output
	}
	lost := w.talk.ID != "" && (errors.Is(err, errSessionLost) || errors.Is(err, errEmptyOutput))
	switch {
	case lost:
		x.startOver(w, err)
	case out != nil:
		x.stop = out.StopReason
		x.keepTalk(w, out)
	}
	w.ended = x.outcome(w, out, err)
	x.stepEnds(turn, w.ended)
	if lost {
		return nil, errStartsOver
	}
	x.hear(ctx, w, turn, out, err)
	if x.working == 0 { // no other agent makes commits at the moment
		if x.history = x.keepCommits(turn); x.history != nil {
			return nil, fmt.Errorf("%w: %w", flow.ErrEnd, x.history)
		}
	}
	if x.brokeOff(err) {
		x.broken = err
		return nil, fmt.Errorf("%w: %w", flow.ErrEnd, err) // also when the step is optional
	}
	return out, err
}

// startOver drops a conversation that the agent cannot go on with.
func (x *taskRun) startOver(w *worker, why error) {
	logger.Runner.Warn("the agent starts over without its session", "task", x.id, "session", w.talk.ID, "error", why)
	if errors.Is(why, errSessionLost) {
		x.note("The agent’s session no longer exists. A new one was started.")
	} else {
		x.note("The agent did not answer in its session. A new one was started.")
	}
	w.talk.ID = ""
}

// keepTalk stores where the agent goes on the next time. The conversation of the agent that has
// changed the files last is also that of the task, in which a conflict is resolved.
func (x *taskRun) keepTalk(w *worker, out *agentOutput) {
	if out.SessionID != "" {
		w.talk.Named = x.toldOfNamed(w.talk)
		w.talk.ID, w.talk.On, w.talk.Told = out.SessionID, out.On, w.told
	}
	x.check("the conversation of an agent", x.store.KeepConversation(x.ctx, x.id, w.role.Slug, w.talk))
	if !w.changesFiles() && x.session != "" || w.talk.ID == "" {
		return
	}
	x.session = w.talk.ID
	env := x.env
	env.Sandbox, env.ModelName = w.talk.On, cmp.Or(out.Model, env.ModelName) // the harness may have chosen the model itself
	if env != x.env {
		x.env = env
		x.setEnvironment(env)
	}
}

// outcome returns how a turn has ended.
func (x *taskRun) outcome(w *worker, out *agentOutput, err error) store.StepOutcome {
	switch {
	case errors.Is(err, errStopped), err != nil && x.r.shutdownCtx.Err() != nil:
		return store.StepStopped
	case err != nil:
		return store.StepFailed
	case !w.judges || cut(out):
		return store.StepDone
	case passes(out.Answer):
		return store.StepPassed
	}
	return store.StepNotPassed
}

// passes reports whether an agent has said that the work holds. An answer without a verdict
// counts as one against it, so that nothing goes on by mistake.
func passes(answer string) bool {
	answer, _ = splitAnswer(answer)
	how, _ := review.Line(answer)
	return how == hooks.Passed
}

// hear takes what an agent has said: evidence, answers to comments, letters, and the answer itself. A
// failure that the agent has reported is an answer as well.
func (x *taskRun) hear(ctx context.Context, w *worker, turn int, out *agentOutput, err error) {
	_, reported := errors.AsType[*agentError](err)
	said, ended := out != nil && (err == nil || reported), err == nil && !cut(out)
	if ended {
		out.Answer = x.partPlan(out.Answer)
	}
	if w.changesFiles() {
		x.takeEvidence(ctx, w, out, ended)
	}
	if said {
		x.takeAnswers(out)
	}
	if ended {
		x.endComments()
		x.mail.endTurn(ctx, turn, out)
	} else {
		x.mail.endTurn(ctx, turn, nil)
	}
	x.looksAgain(ctx)
	if !said {
		x.setSession(x.session, x.turns)
		if x.brokeOff(err) && w.goesOn() && !x.mail.owes() {
			x.messagesRead() // they are in the conversation that it goes on with
		}
		return
	}
	if !x.aside || !x.shows.asked { // that it has shown the rest now is not what the task has come to
		x.sayOutput(out)
	}
	if x.aside {
		x.setSession(x.session, x.turns)
	} else {
		x.result = out.Answer
		x.setResult(x.result, x.session, out.StopReason, x.turns)
	}
	if !x.mail.owes() {
		x.messagesRead()
	}
}

func (x *taskRun) sayOutput(out *agentOutput) {
	x.event(store.EventTypeOutput, map[string]string{
		"result": out.Answer, "stop_reason": out.StopReason, "session_id": out.SessionID,
	})
}

// looksAgain has the run be about the work when an agent has changed files in one that began
// aside. What an agent answers to another task alone is not what the task has come to.
func (x *taskRun) looksAgain(ctx context.Context) {
	if x.before != nil && !readTrees(ctx, x.worktrees).same(*x.before) {
		x.before, x.aside = nil, false
	}
}

// connect tells an agent where the other tasks are described and where it
// writes to them, and lets it write pages for the person.
func (x *taskRun) connect(opts *runAgentOpts) {
	defer x.span("board_context", "board_context_"+strconv.Itoa(x.turns))()
	folder := x.r.folderOf(x.id)
	opts.Env = boardEnv(folder, x.writeBoard())
	x.r.layOutParts(x.r.recordIn(x.store, x.leadID()))
	if x.mail != nil {
		opts.Env["WALLFACER_TASK_DIR"] = string(folder)
		opts.Writable = append(opts.Writable, string(folder))
	}
	pages := page.Of(x.store.DataDir())
	if err := pages.Make(); err != nil {
		logger.Runner.Warn("the agent may be unable to write a page", "task", x.id, "error", err)
		return
	}
	opts.Writable = append(opts.Writable, pages.Dir())
}

// writeBoard writes the tasks of the workspace as they are now into the folder of
// the task, and returns the worktrees that the agent may read. The agent can do
// without, so a board that cannot be written is only logged. A part has none, because its lead
// thinks of the other tasks.
func (x *taskRun) writeBoard() (siblings map[string]map[string]string) {
	if x.task.IsPart() {
		return nil
	}
	board, siblings, err := x.r.generateBoardContextAndMounts(x.r.homeOf(x.id), x.id, x.task.MountWorktrees)
	if err == nil {
		err = x.r.folderOf(x.id).writeBoard(board)
	}
	if err != nil {
		logger.Runner.Warn("describe the board", "task", x.id, "error", err)
	}
	return siblings
}

// keepCommits records the commits that the agents made up to a turn. Those of a part that only
// reads go with its copy.
func (x *taskRun) keepCommits(turn int) error {
	if x.onlyReads() {
		return nil
	}
	return x.r.captureTaskCommits(x.ctx, x.id, turn)
}

// makeScratch makes the empty folder for the agents that ask for none, if there are any.
func (x *taskRun) makeScratch() (remove func(), err error) {
	for _, step := range x.flow.Steps {
		role, ok := x.r.agents.get().Get(step.AgentSlug)
		if !ok || bindingFor(role).Workspace {
			continue
		}
		if x.scratch, err = os.MkdirTemp(x.r.tmpDir, "wallfacer-steps-*"); err != nil {
			return nil, err
		}
		return func() { _ = os.RemoveAll(x.scratch) }, nil // in the temporary folder
	}
	return func() {}, nil
}
