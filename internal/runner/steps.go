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
	"strings"
	"sync"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/flow"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/store"
)

// stepsRun is a run of a flow whose steps have a fixed order. Every launch of
// an agent is a turn of the task, and the answer of the last step is the task's
// result. It is the [flow.Crew] of the run.
type stepsRun struct {
	*taskRun
	scratch string   // the empty folder of the agents that ask for none
	spent   *overrun // the budget that is used up, once it is
	history error    // the commits could not be recorded

	mu     sync.Mutex // guards what follows, and the turns, while steps run
	ended  map[string]stepEnd
	broken error // why a step broke off, see brokeOff
}

// stepEnd is what the last turn of a step left.
type stepEnd struct {
	out *agentOutput
	err error
	// works is set for an agent that changes the task's folders. Its session
	// is the one that a conflict in the commit is resolved in.
	works bool
}

// errOverBudget ends a run whose task has spent its limit.
var errOverBudget = errors.New("the budget of the task is used up")

// runSteps runs the agents of a flow with a fixed sequence, in the task's
// worktrees, and hands the task to its user. Feedback, a retry and a conflict
// begin at the first step again, which is told the task and what the run is
// for.
func (x *taskRun) runSteps(ctx context.Context) {
	finish, ok := x.setUp(ctx)
	if !ok {
		return
	}
	defer finish()
	scratch, err := os.MkdirTemp(x.r.tmpDir, "wallfacer-steps-*")
	if err != nil {
		x.r.failTask(x.taskRecord, failure{err: err})
		return
	}
	defer func() { _ = os.RemoveAll(scratch) }() // in the temporary folder
	run := &stepsRun{taskRun: x, scratch: scratch, ended: map[string]stepEnd{}}

	err = flow.Execute(ctx, x.flow, x.fresh, run)
	if err != nil && run.history == nil {
		run.history = run.keep(ctx) // of a stage that did not come to its end
	}
	if _, reported := errors.AsType[*agentError](err); reported && run.spent == nil {
		run.spent = x.overBudget()
	}
	switch {
	case run.history != nil:
		x.r.failTask(x.taskRecord, commitHistoryFailure(run.history))
	case run.spent != nil:
		x.pauseForBudget(run.spent)
	case x.brokeOff(err):
		x.breakOff(nil, err)
	case err != nil:
		x.r.failTask(x.taskRecord, failure{err: err, session: x.session, turns: x.turns})
	default:
		_, out := run.outcome()
		x.mail.endTurn(ctx, x.turns, cmp.Or(out, &agentOutput{})) // no step has to have an answer
		x.messagesRead()
		x.wait()
	}
}

// RunStep runs the agent of a step until it has an answer.
func (x *stepsRun) RunStep(ctx context.Context, step flow.Step, prompt string) (string, error) {
	role, ok := x.r.agents.get().Get(step.AgentSlug)
	if !ok {
		return "", fmt.Errorf("unknown agent %q", step.AgentSlug)
	}
	switch role.Slug {
	case agents.Title.Slug, agents.Oversight.Slug, agents.CommitMessage.Slug:
		// Every task gets these when it is created, waits and is committed.
		// Their agents work on what the runner knows then, not on a prompt.
		return "", nil
	case agents.Testing.Slug:
		prompt = x.testPrompt(step, prompt)
	}
	session := ""
	for {
		out, err := x.launch(ctx, role, prompt, session)
		if err != nil {
			return "", err
		}
		if !cut(out) || out.SessionID == "" || x.overBudget() != nil {
			return out.Answer, nil
		}
		if out.StopReason == "max_tokens" {
			x.r.notifyStopReason(x.id, out.StopReason)
		}
		session = out.SessionID
	}
}

// testPrompt asks the test agent to verify what the steps before it did.
func (x *stepsRun) testPrompt(step flow.Step, input string) string {
	said := input
	if step.InputFrom == "" {
		_, out := x.outcome()
		if said = ""; out != nil {
			said = out.Answer
		}
	}
	return x.r.promptsMgr.TestVerification(prompts.TestData{
		OriginalPrompt: x.fresh, Criteria: strings.TrimSpace(x.task.Criteria), ImplResult: strings.TrimSpace(said),
	})
}

// launch gives the agent of a step one turn: on prompt, or to go on with what it
// said in session.
func (x *stepsRun) launch(ctx context.Context, role AgentRole, prompt, session string) (*agentOutput, error) {
	opts := runAgentOpts{
		Name:    "wallfacer-" + role.Slug + "-" + x.id.String()[:8],
		Session: session, Fresh: prompt, Worktrees: x.worktrees, Scratch: x.scratch,
	}
	if choiceOfRole(role).IsZero() && bindingFor(role).Activity == activityImplementation {
		opts.On = x.on
	}
	if session != "" {
		prompt = ""
	}
	inFolders := bindingFor(role).Workspace

	// The summary of a task finds the time of a turn by counting the spans, so
	// they begin in the order of the turns.
	x.mu.Lock()
	x.turns++
	turn := x.turns
	opts.Turn = turn
	if inFolders {
		x.connect(&opts)
	}
	end := x.span("agent_turn", "agent_turn_"+strconv.Itoa(turn))
	x.mu.Unlock()

	logger.Runner.Info("step", "task", x.id, "agent", role.Slug, "turn", turn)
	res, err := x.r.runTaskAgent(ctx, role, x.task, prompt, opts)
	end()
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.broken == nil && x.brokeOff(err) {
		x.broken = err
	}
	if res == nil {
		return nil, err
	}
	x.saveTurn(turn, res, nil)
	if res.Output == nil {
		return nil, err
	}
	if _, reported := errors.AsType[*agentError](err); err == nil || reported {
		x.event(store.EventTypeOutput, map[string]string{
			"result": res.Output.Answer, "stop_reason": res.Output.StopReason, "session_id": res.Output.SessionID,
		})
	}
	x.ended[role.Slug] = stepEnd{out: res.Output, err: err, works: inFolders && role.Slug != agents.Testing.Slug}
	return res.Output, err
}

// StageDone keeps what the steps of a stage did, and ends the run when the task
// is cancelled or has spent its limit.
func (x *stepsRun) StageDone() error {
	if x.history = x.keep(x.ctx); x.history != nil {
		return x.history
	}
	if x.r.isCancelled(x.id) {
		return errStopped
	}
	if x.broken != nil {
		return x.broken // also when the step was optional
	}
	if x.spent = x.overBudget(); x.spent != nil {
		return errOverBudget
	}
	return nil
}

// keep stores the outcome so far and the commits. No step runs meanwhile.
func (x *stepsRun) keep(ctx context.Context) error {
	session, out := x.outcome()
	x.session = session
	if out != nil {
		x.keepResult(ctx, out)
	} else {
		x.setTurns(x.turns)
	}
	return x.keepCommits(x.turns)
}

// outcome returns the answer of the last step that has one, and the session to
// go on with: that of the last agent that changes the folders, else of any.
// The order is that of the flow, whichever of two steps ended first.
func (x *stepsRun) outcome() (session string, answer *agentOutput) {
	x.mu.Lock()
	defer x.mu.Unlock()
	session = x.session
	for _, step := range x.flow.Steps {
		end, ok := x.ended[step.AgentSlug]
		if !ok {
			continue
		}
		if end.err == nil {
			answer = end.out
		}
		if end.out.SessionID != "" && (end.works || session == "") {
			session = end.out.SessionID
		}
	}
	return session, answer
}
