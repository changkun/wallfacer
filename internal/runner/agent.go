// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/pkg/circuitbreaker"
	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/atwork"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/material"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/store"
)

// AgentRole is the descriptor of a role in the agents catalog.
type AgentRole = agents.Role

// runAgentOpts is what one run of a role can set beyond the role.
type runAgentOpts struct {
	// Name is the name of the process. Empty: one made from the role.
	Name string
	// Session is the conversation to go on with. Fresh is the prompt for a
	// harness that cannot go on with it, because it has no sessions or is not
	// the one that began it.
	Session string
	Fresh   string
	// On is what the agent runs on, when that is decided. The zero value has it decided by
	// what was chosen for its role.
	On harness.Pick
	// Activity replaces the role's own activity in labels and accounts.
	Activity store.SandboxActivity
	// Turn is the turn that the tokens are booked on; 0 counts as 1.
	Turn int
	// Worktrees are the worktrees to work in, by repository.
	Worktrees map[string]string
	// Scratch is the folder for a role that works in none of the task's. Empty:
	// that of this program.
	Scratch string
	// Material has the files that the prompt names, for a role that works in no folder.
	Material *material.Folder
	// Env is passed to the agent.
	Env map[string]string
	// Writable are the folders outside of the worktrees that the agent writes into.
	Writable []string
	// NoHelpers is for an agent that has others work by a plan; see harness.Request.
	NoHelpers bool
	// Live gets the output while the agent prints it, and Events what it does.
	Live, Events io.Writer
	// Launched is called for every agent that works, with what asks it to end.
	Launched func(stop func())
	// Meter gets for how long the agent works and what it uses.
	Meter *meter
	// Breaker keeps the agent from starting while launches keep failing.
	Breaker *circuitbreaker.Breaker
}

// agentResult is what a run left. A failed run has one as well when its
// process ran: what it printed and spent until then.
type agentResult struct {
	Output    *agentOutput // nil when nothing could be read from the output
	Parsed    any
	RawStdout []byte
	RawStderr []byte
	Events    []byte // what the agent did, see [harness.Listen]
}

// agentOutput is what an agent has said, and the harness that it ran on.
type agentOutput struct {
	harness.Output

	On harness.ID
}

// runAgent runs a role once, on what was chosen for it, and on the models of another
// account when that one is at its limit. With a task, the run is on the task's timeline and
// its tokens are in the task's accounts.
func (r *Runner) runAgent(ctx context.Context, role AgentRole, task *store.Task, prompt string, opts runAgentOpts) (*agentResult, error) {
	binding := bindingFor(role)
	activity := binding.Activity
	if opts.Activity != "" {
		activity = opts.Activity
	}
	preamble := ""
	if role.PromptTmpl != "" {
		preamble = role.PromptTmpl + "\n\n"
	}
	run := agentRun{
		role:     role.Slug,
		activity: activity,
		name:     opts.Name,
		prompt:   preamble + prompt,
		session:  opts.Session,
		env:      opts.Env,
		live:     opts.Live,
		events:   opts.Events,
		launched: opts.Launched,
		breaker:  opts.Breaker,
		reads:    binding.ReadsOnly,
		writable: opts.Writable,
		single:   opts.NoHelpers,
	}
	if run.need = needOf(role, task); activity != activityImplementation {
		run.need = needOf(role, nil) // whoever reviews simple work is no less good for that
	}
	if opts.Fresh != "" {
		run.fresh = preamble + opts.Fresh
	}
	if run.name == "" {
		run.name = "wallfacer-" + role.Slug + "-" + uuid.NewString()[:8]
	}
	owner := uuid.Nil // no task: the workspace on screen
	if task != nil {
		owner = task.ID
		run.at = r.pieceOf(task.ID)
	}
	if binding.Workspace {
		run.dir = r.homeOf(owner).workDir(opts.Worktrees)
	} else {
		run.dir, run.anywhere = opts.Scratch, true
	}
	if task != nil && activity == activityImplementation {
		run.copies = copiesOf(opts.Worktrees, run.dir)
	}
	if opts.Material != nil {
		run.readFrom(opts.Material)
	}
	if binding.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, binding.Timeout)
		defer cancel()
	}

	run.computer = r.Computer("")
	if task != nil {
		run.computer = r.computerFor(task)
	}
	on := opts.On
	if on.Harness == "" {
		// When nothing is ready, the agent is started all the same and its program says why.
		on, _ = run.computer.For(choiceFor(r.settings(), role, task), run.need)
	}
	attempt := func(on harness.Pick) (*agentResult, error) {
		if task == nil {
			return r.runOn(ctx, on, run)
		}
		defer r.record(task.ID).span("container_run", string(activity))()
		run.shift = opts.Meter.shift()
		defer run.shift.end()
		res, err := r.runOn(ctx, on, run)
		if res != nil && res.Output != nil {
			r.recordUsage(task.ID, activity, opts.Turn, res.Output)
		}
		return res, err
	}
	res, err := withRelief(run.computer, on, run.need, attempt, func(from, to harness.Provider) {
		logger.Runner.Warn("an account is at its limit; another one takes over", "role", role.Slug, "agent", run.name, "account", from.Account, "next", to.Account)
		if task != nil {
			r.record(task.ID).note(fmt.Sprintf("%s reached its usage limit. %s continues.", from.Label, to.Label))
		}
	})
	if err != nil {
		return res, err
	}
	if res.Parsed, err = binding.Parse(res.Output.Answer); err != nil {
		return res, fmt.Errorf("%s: %w", role.Slug, err)
	}
	return res, nil
}

// withRelief does attempt on a pick. When its account is at its limit, one of another account
// gets the work once; before is called in between.
func withRelief(on harness.Computer, pick harness.Pick, need harness.Need, attempt func(harness.Pick) (*agentResult, error), before func(from, to harness.Provider)) (*agentResult, error) {
	res, err := attempt(pick)
	if !errors.Is(err, ErrLimit) {
		return res, err
	}
	from, to, relief, ok := on.Relief(pick, need)
	if !ok {
		return res, err
	}
	before(from, to)
	res, reliefErr := attempt(relief)
	if reliefErr != nil {
		return res, fmt.Errorf("%w; %s could not take over: %w", reliefErr, to.Label, err)
	}
	return res, nil
}

// ask runs one agent outside any task and returns its answer. The answer is
// the agent's last word of a run that succeeded, never an error message.
func (r *Runner) ask(ctx context.Context, chosen harness.Choice, run agentRun) (*agentOutput, error) {
	run.name = "wallfacer-" + run.role + "-" + uuid.NewString()[:8]
	run.computer = r.Computer(run.at.Workspace, run.folders...)
	on, _ := run.computer.For(chosen, run.need) // see runAgent
	if _, _, other, ok := run.computer.Relief(on, run.need); run.second && ok {
		on = other
	}
	if err := run.computer.Allows(harness.Pick{Harness: chosen.Harness}); err != nil && run.session != "" && on.Harness != chosen.Harness {
		return nil, fmt.Errorf("%s: %w", run.role, err) // the one that takes its place does not know the session
	}
	attempt := func(on harness.Pick) (*agentResult, error) {
		res, err := r.runOn(ctx, on, run)
		if run.book != nil && res != nil && res.Output != nil && res.Output.Usage != (harness.Usage{}) {
			run.book(res.Output)
		}
		return res, err
	}
	var res *agentResult
	var err error
	if run.alone {
		res, err = attempt(on)
	} else {
		res, err = withRelief(run.computer, on, run.need, attempt, func(from, to harness.Provider) {
			logger.Runner.Warn("an account is at its limit; another one takes over", "agent", run.name, "account", from.Account, "next", to.Account)
		})
	}
	if err != nil {
		return nil, err
	}
	return res.Output, nil
}

// agentRun is a piece of work for an agent, on whichever harness.
type agentRun struct {
	role     string // names the run in errors
	at       atwork.Piece
	activity store.SandboxActivity
	book     func(*agentOutput) // gets what a run of ask has used, also one that failed
	name     string             // of the process
	prompt   string
	session  string
	fork     bool             // answers in a copy of session, which stays as it is
	reads    bool             // changes no file
	looks    bool             // reads the files in dir, which is made for it, and does nothing else
	fresh    string           // see runAgentOpts; empty: prompt serves every harness
	dir      string           // the folder to work in; one without tools gets an empty one
	anywhere bool             // dir is only a place to be
	folders  []string         // whose work it is about
	copies   []string         // that the agent of a task works in; what it does there is shown while it does it
	computer harness.Computer // which accounts may be used
	need     harness.Need
	alone    bool     // no other account takes over at a limit
	second   bool     // starts with the account that would take over
	writable []string // see harness.Request
	single   bool     // starts no agents of its program's own
	env      map[string]string
	live     io.Writer
	events   io.Writer
	launched func(stop func())
	shift    *shift
	breaker  *circuitbreaker.Breaker
}

// readFrom has the agent read the files that its prompt names, and nothing else. Without any
// it has all that it needs, and no tool.
func (run *agentRun) readFrom(files *material.Folder) {
	run.dir, run.anywhere = files.Path(), false
	run.looks, run.need.Toolless, run.need.Apart = files.Path() != "", files.Path() == "", true
}

// material returns a folder for what an agent has to read, and what removes it.
func (r *Runner) material() (*material.Folder, func()) {
	files := material.In(r.tmpDir)
	return files, func() {
		if err := files.Remove(); err != nil {
			logger.Runner.Warn("what an agent had to read stays", "folder", files.Path(), "error", err)
		}
	}
}

// runOn runs the agent on a pick and returns when it has ended. The error
// is one of those in failures.go, the context's, or why it did not start.
func (r *Runner) runOn(ctx context.Context, on harness.Pick, run agentRun) (*agentResult, error) {
	if err := run.computer.Allows(on); err != nil {
		return nil, fmt.Errorf("%s: %w", run.role, err)
	}
	if h, ok := harness.Lookup(on.Harness); ok && !h.Can().Resume && run.fresh != "" {
		run.prompt, run.session = run.fresh, ""
	}
	if run.breaker != nil && !run.breaker.Allow() {
		return nil, fmt.Errorf("%s: circuit breaker open: agents could not be started several times in a row", run.role)
	}
	ctx, end := context.WithCancelCause(ctx)
	defer end(nil)

	var stdout, stderr, events bytes.Buffer
	agent := harness.Follow(on.Harness, tee(&events, run.events))
	if run.live == nil {
		run.live = io.Discard
	}
	said, warned := &lineWriter{to: run.live}, &lineWriter{to: run.live}
	heard := &silence{limit: r.silence, end: end}
	defer heard.stop()
	var work *atwork.Work
	defer func() {
		if work != nil {
			work.End()
		}
	}()
	code, err := r.place.Ask(ctx, r.placeRun(on, run), place.Told{
		Agent: agent,
		// From here on, because an agent can wait for others to end before it works.
		Began: func(stop func()) {
			if run.breaker != nil {
				run.breaker.RecordSuccess()
			}
			if run.launched != nil {
				run.launched(stop)
			}
			run.shift.begin()
			work = r.atWork.Begin(run.at, run.activity)
			heard.begin()
			agent.Heard = hearing(agent, run.shift, work, run.copies)
		},
		Stdout: io.MultiWriter(&stdout, heard, said),
		Stderr: io.MultiWriter(&stderr, heard, warned),
	})
	if _, ok := errors.AsType[*place.NotStarted](err); ok {
		switch {
		case run.breaker == nil:
		case ctx.Err() != nil: // a run that was stopped says nothing about launches
			run.breaker.Release()
		default:
			run.breaker.RecordFailure()
		}
		return nil, fmt.Errorf("launch the %s agent: %w", run.role, err)
	}
	said.flush()
	warned.flush()

	res := &agentResult{RawStdout: stdout.Bytes(), RawStderr: stderr.Bytes(), Events: events.Bytes()}
	printed := strings.TrimSpace(stdout.String())
	out := &agentOutput{Output: agent.Output, On: on.Harness}
	if out.Read || out.SessionID != "" {
		res.Output = out
	}
	switch {
	case ctx.Err() != nil:
		return res, fmt.Errorf("%s: the agent was stopped: %w", run.role, context.Cause(ctx))
	case err != nil:
		return res, fmt.Errorf("%s: wait for the agent: %w", run.role, err)
	case out.Failed:
		return res, &agentError{role: run.role, text: strings.TrimSpace(out.Answer), reason: reasonOf(out, stderr.String())}
	case code != 0 && !out.Ended:
		return res, &exitError{role: run.role, code: code, stderr: stderr.String(), stdout: printed, reason: reasonOf(out, stderr.String()+"\n"+printed)}
	case printed == "":
		return res, fmt.Errorf("%s: %w", run.role, errEmptyOutput)
	case !out.Read:
		// Pi asks what to do about a session of another folder, and ends without an error.
		err := fmt.Errorf("%s: parse output: no event of the agent in it (raw: %s)", run.role, sanitize.Truncate(printed, 200))
		return res, errors.Join(err, reasonOf(out, printed))
	case code != 0:
		logger.Runner.Warn("the agent gave its result and exited with an error", "role", run.role, "code", code, "harness", on.Harness)
	}
	return res, nil
}

// hearing returns what is done with each event of an agent: its shift gets what it has used, and
// those who look at the work in copies see what it does there.
func hearing(agent *harness.Listener, s *shift, work *atwork.Work, copies []string) func(harness.Event) {
	does := func(harness.Event) {}
	if len(copies) > 0 {
		does = follow(work, copies).hear
	}
	return func(e harness.Event) {
		s.tell(agent.SoFar)
		does(e)
	}
}

// tee returns a writer to those of the writers that there are.
func tee(writers ...io.Writer) io.Writer {
	return io.MultiWriter(slices.DeleteFunc(writers, func(w io.Writer) bool { return w == nil })...)
}

// placeRun returns a run on a pick as the place gets it.
func (r *Runner) placeRun(on harness.Pick, run agentRun) place.Run {
	if run.need.Toolless {
		run.dir = "" // it gets an empty one
	}
	what := place.Run{
		Harness: on.Harness, Name: run.name, Env: maps.Clone(run.env),
		Prompt: run.prompt, Cwd: run.dir, Writable: run.writable, Room: r.roomOf(run.dir), Model: on.Model, SessionID: run.session, Fork: run.fork,
		// Without the full permission a program waits for an approval that nobody can give.
		Permission: harness.PermissionFull, NoHelpers: run.single,
	}
	if run.at.Kind == atwork.Task {
		what.Task = run.at.ID
	}
	if r.entered != nil {
		what.Settings = r.entered.Values()
	}
	switch {
	case run.need.Toolless:
		what.Permission = harness.PermissionNone
	case run.looks:
		what.Permission = harness.PermissionLook
	case run.reads:
		what.Permission = harness.PermissionReadOnly
	}
	return what
}

// roomOf returns the folder below that of all worktrees in which a folder is, and nothing for a
// folder of the person. A task has its worktrees there, and what it exchanges with this server.
func (r *Runner) roomOf(dir string) string {
	rel, err := filepath.Rel(r.worktreesDir, dir)
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		return ""
	}
	room, _, _ := strings.Cut(rel, string(filepath.Separator))
	return filepath.Join(r.worktreesDir, room)
}

// recordUsage books the tokens and the cost of one run on the task and on the
// turn. A run without any is not booked.
func (r *Runner) recordUsage(taskID uuid.UUID, activity store.SandboxActivity, turn int, out *agentOutput) {
	if out.Usage == (harness.Usage{}) {
		return
	}
	t := r.record(taskID)
	turnUsage := out.record(activity)
	turnUsage.Turn = max(turn, 1)
	t.check("the use of tokens", t.store.AccumulateSubAgentUsage(t.ctx, taskID, activity, turnUsage.Usage()))
	t.check("the use of tokens of a turn", t.store.AppendTurnUsage(taskID, turnUsage))
	t.check("the use of tokens under the rules", turnUsage.Usage().Spend(r.rules, r.foldersOf(t)...))
}

// taskUsage is what an agent has used, in the form of the accounts of a task.
func taskUsage(u harness.Usage) store.TaskUsage {
	return store.TaskUsage{
		InputTokens: u.InputTokens, OutputTokens: u.OutputTokens,
		CacheReadInputTokens: u.CacheReadTokens, CacheCreationTokens: u.CacheCreationTokens, CostUSD: u.CostUSD,
	}
}

// record is what a run has used, for the accounts.
func (o *agentOutput) record(activity store.SandboxActivity) store.TurnUsageRecord {
	return store.TurnUsageRecord{
		Timestamp:            time.Now().UTC(),
		InputTokens:          o.Usage.InputTokens,
		OutputTokens:         o.Usage.OutputTokens,
		CacheReadInputTokens: o.Usage.CacheReadTokens,
		CacheCreationTokens:  o.Usage.CacheCreationTokens,
		CostUSD:              o.Usage.CostUSD,
		StopReason:           o.StopReason,
		Sandbox:              o.On,
		SubAgent:             activity,
	}
}

// runTaskAgent runs an agent that works on the task itself. While it runs, its
// output is in the task's live log, and StopAgents stops it.
func (r *Runner) runTaskAgent(ctx context.Context, role AgentRole, task *store.Task, prompt string, opts runAgentOpts) (*agentResult, error) {
	// Until there is a process to ask, stopping the agent ends the wait for a
	// free place.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	agent := &workingAgent{stop: cancel}
	live, leave := r.working.join(task.ID, agent)
	defer leave()
	if r.isStopped(task.ID) {
		return nil, errStopped
	}

	opts.Live, opts.Events = live.printed, live.events.of(opts.Turn)
	opts.Breaker = r.launchCB
	opts.Launched = agent.setStop
	res, err := r.runAgent(ctx, role, task, prompt, opts)
	if err != nil && agent.wasStopped() {
		err = fmt.Errorf("%w: %w", errStopped, err)
	}
	return res, err
}

// isCancelled reports whether the user has cancelled or deleted the task.
func (r *Runner) isCancelled(taskID uuid.UUID) bool {
	task, err := r.taskStore(taskID).GetTask(r.shutdownCtx, taskID)
	return err != nil || task.Status == store.TaskStatusCancelled
}

// isStopped reports whether no agent may begin a turn: the user has stopped, cancelled or
// deleted the task. Asked after the agent has joined those that StopAgents stops, it leaves no
// moment in which a stop is missed.
func (r *Runner) isStopped(taskID uuid.UUID) bool {
	task, err := r.taskStore(taskID).GetTask(r.shutdownCtx, taskID)
	return err != nil || task.Status == store.TaskStatusCancelled || task.IsStopped()
}
