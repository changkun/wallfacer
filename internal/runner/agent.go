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
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/pkg/circuitbreaker"

	"latere.ai/x/wallfacer/internal/agentgraph"
	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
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
	// Model replaces the configured model on the harness the task runs on.
	Model string
	// SmallModel selects the configured title model instead of the default one.
	SmallModel bool
	// Activity replaces the role's own activity in labels and accounts.
	Activity store.SandboxActivity
	// Turn is the turn that the tokens are booked on; 0 counts as 1.
	Turn int
	// Worktrees are the worktrees to work in, by repository.
	Worktrees map[string]string
	// Scratch is the folder for a role that works in none of the task's. Empty:
	// that of this program.
	Scratch string
	// Env is passed to the agent.
	Env map[string]string
	// Writable is a folder outside of the worktrees that the agent writes into.
	Writable string
	// Live gets the output while the agent prints it.
	Live io.Writer
	// Launched is called with every process that is started.
	Launched func(executor.Handle)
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
}

// runAgent runs a role once: on its own harness, else on the one the task or
// the settings choose, and on codex when claude is at its limit. With a task,
// the run is on the task's timeline and its tokens are in the task's accounts.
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
	primary := r.harnessForRole(role, task, binding.Activity)
	run := agentRun{
		role:    role.Slug,
		name:    opts.Name,
		prompt:  preamble + prompt,
		session: opts.Session,
		env:     opts.Env,
		labels:  map[string]string{"wallfacer.task.activity": string(activity)},
		model: func(sb harness.ID) string {
			switch {
			case opts.Model != "" && sb == primary:
				return opts.Model
			case opts.SmallModel:
				return r.titleModelFromEnvForSandbox(sb)
			default:
				return r.modelFromEnvForSandbox(sb)
			}
		},
		live:     opts.Live,
		launched: opts.Launched,
		breaker:  opts.Breaker,
	}
	if opts.Writable != "" {
		run.writable = []string{opts.Writable}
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
		run.labels["wallfacer.task.id"] = task.ID.String()
		run.labels["wallfacer.task.prompt"] = truncate(prompt, 80)
	}
	if binding.Workspace {
		run.dir = r.homeOf(owner).workDir(opts.Worktrees)
	} else {
		run.dir, run.anywhere = opts.Scratch, true
	}
	if binding.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, binding.Timeout)
		defer cancel()
	}

	attempt := func(sb harness.ID) (*agentResult, error) {
		if task == nil {
			return r.runOn(ctx, sb, run)
		}
		defer r.record(task.ID).span("container_run", string(activity))()
		res, err := r.runOn(ctx, sb, run)
		if res != nil && res.Output != nil {
			r.recordUsage(task.ID, activity, opts.Turn, res.Output)
		}
		return res, err
	}
	res, err := codexAfterLimit(primary, attempt, func() {
		logger.Runner.Warn("claude is at its limit; codex takes over", "role", role.Slug, "agent", run.name)
		if task != nil {
			r.record(task.ID).note("Claude is at its usage limit, so Codex takes over.")
		}
	})
	if err != nil {
		return res, err
	}
	if res.Parsed, err = binding.Parse(res.Output.Result); err != nil {
		return res, fmt.Errorf("%s: %w", role.Slug, err)
	}
	return res, nil
}

// harnessForRole returns the harness a role runs on: the one it is pinned to,
// else the task's or the configured one for the activity.
func (r *Runner) harnessForRole(role AgentRole, task *store.Task, activity store.SandboxActivity) harness.ID {
	if pin := harness.ID(strings.ToLower(strings.TrimSpace(role.Harness))); pin.IsValid() {
		return pin
	}
	return r.sandboxForTaskActivity(task, activity)
}

// codexAfterLimit does attempt on sb. When that is claude and claude is at its
// limit, codex gets the work once; before is called in between.
func codexAfterLimit(sb harness.ID, attempt func(harness.ID) (*agentResult, error), before func()) (*agentResult, error) {
	res, err := attempt(sb)
	if sb != harness.Claude || !errors.Is(err, errLimit) {
		return res, err
	}
	before()
	res, codexErr := attempt(harness.Codex)
	if codexErr != nil {
		return res, fmt.Errorf("%w; codex could not take over: %w", codexErr, err)
	}
	return res, nil
}

// ask runs one agent outside any task and returns its answer. The answer is
// the agent's last word of a run that succeeded, never an error message.
func (r *Runner) ask(ctx context.Context, sb harness.ID, run agentRun, codexToo bool) (*agentOutput, error) {
	run.name = "wallfacer-" + run.role + "-" + uuid.NewString()[:8]
	if run.model == nil {
		run.model = r.modelFromEnvForSandbox
	}
	attempt := func(sb harness.ID) (*agentResult, error) { return r.runOn(ctx, sb, run) }
	var res *agentResult
	var err error
	if codexToo {
		res, err = codexAfterLimit(sb, attempt, func() {
			logger.Runner.Warn("claude is at its limit; codex takes over", "agent", run.name)
		})
	} else {
		res, err = attempt(sb)
	}
	if err != nil {
		return nil, err
	}
	return res.Output, nil
}

// agentRun is a piece of work for an agent, on whichever harness.
type agentRun struct {
	role     string // names the run in errors
	name     string // of the process
	prompt   string
	session  string
	fresh    string   // see runAgentOpts; empty: prompt serves every harness
	dir      string   // the folder to work in; empty for an agent that only reads its prompt
	anywhere bool     // dir is only a place to be
	writable []string // see executor.Spec
	env      map[string]string
	labels   map[string]string
	model    func(harness.ID) string
	live     io.Writer
	launched func(executor.Handle)
	breaker  *circuitbreaker.Breaker
}

// runOn runs the agent on one harness and returns when it has ended. The error
// is one of those in failures.go, the context's, or that of a launch.
func (r *Runner) runOn(ctx context.Context, sb harness.ID, run agentRun) (*agentResult, error) {
	if h, ok := harness.Lookup(sb); ok && !h.Resumes() && run.fresh != "" {
		run.prompt, run.session = run.fresh, ""
	}
	if harness.InProcess(sb) {
		return r.runInProcess(ctx, sb, run)
	}
	if run.breaker != nil && !run.breaker.Allow() {
		return nil, fmt.Errorf("%s: circuit breaker open: agents could not be started several times in a row", run.role)
	}
	handle, err := r.backend.Launch(ctx, r.processSpec(sb, run))
	if err != nil {
		// A run that was stopped says nothing about launches. When it was the
		// trial after a pause, though, only a result makes room for another.
		if run.breaker != nil && (ctx.Err() == nil || run.breaker.State() == circuitbreaker.HalfOpen) {
			run.breaker.RecordFailure()
		}
		return nil, fmt.Errorf("launch the %s agent: %w", run.role, err)
	}
	if run.breaker != nil {
		run.breaker.RecordSuccess()
	}
	if run.launched != nil {
		run.launched(handle)
	}

	res := &agentResult{}
	var wg sync.WaitGroup
	for _, stream := range []struct {
		from io.Reader
		to   *[]byte
	}{{handle.Stdout(), &res.RawStdout}, {handle.Stderr(), &res.RawStderr}} {
		wg.Go(func() {
			var all bytes.Buffer
			var to io.Writer = &all
			if run.live != nil {
				lines := &lineWriter{to: run.live}
				defer lines.flush()
				to = io.MultiWriter(&all, lines)
			}
			_, _ = io.Copy(to, stream.from) // what was read until then is the output
			*stream.to = all.Bytes()
		})
	}
	wg.Wait()
	code, waitErr := handle.Wait()

	stdout := strings.TrimSpace(string(res.RawStdout))
	out, parseErr := parseHarnessOutput(sb, stdout)
	res.Output = out
	switch {
	case ctx.Err() != nil:
		// The process may outlive the context by a moment.
		_ = handle.Kill()
		return res, fmt.Errorf("%s: the agent was stopped: %w", run.role, ctx.Err())
	case waitErr != nil:
		return res, fmt.Errorf("%s: wait for the agent: %w", run.role, waitErr)
	case out != nil && out.IsError:
		return res, &agentError{role: run.role, text: strings.TrimSpace(out.Result), reason: reasonIn(out.Result + "\n" + string(res.RawStderr))}
	case code != 0 && (out == nil || !out.Ended):
		return res, &exitError{role: run.role, code: code, stderr: string(res.RawStderr), stdout: stdout, reason: reasonIn(string(res.RawStderr) + "\n" + stdout)}
	case stdout == "":
		return res, fmt.Errorf("%s: %w", run.role, errEmptyOutput)
	case parseErr != nil:
		return res, fmt.Errorf("%s: parse output: %w (raw: %s)", run.role, parseErr, truncate(stdout, 200))
	case code != 0:
		logger.Runner.Warn("the agent gave its result and exited with an error", "role", run.role, "code", code, "harness", sb)
	}
	return res, nil
}

// runInProcess runs an agent on the harness that is a part of this program. It
// can only answer a prompt here; a task that works in its folders on this
// harness does not come through a role (see agentic.go). Such a run reports no
// tokens.
func (r *Runner) runInProcess(ctx context.Context, sb harness.ID, run agentRun) (*agentResult, error) {
	if run.dir != "" && !run.anywhere {
		return nil, fmt.Errorf("%s: harness %q runs in-process and cannot run a role that works in the workspace", run.role, sb)
	}
	cfg, err := r.agenticModelConfig()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", run.role, err)
	}
	if model := run.model(sb); model != "" {
		cfg.Model = model
	}
	res, err := agentgraph.RunAgent(ctx, run.name, cfg, run.role, "", run.prompt, "", nil)
	if err != nil {
		return nil, fmt.Errorf("%s: in-process run: %w", run.role, err)
	}
	return &agentResult{Output: &agentOutput{Result: res.Final, StopReason: "end_turn", Ended: true, ActualSandbox: sb}}, nil
}

// processSpec describes the process of a run on one harness.
func (r *Runner) processSpec(sb harness.ID, run agentRun) executor.Spec {
	model := run.model(sb)
	spec := executor.Spec{
		Name:    run.name,
		EnvFile: r.resolveEnvFile(),
		Env:     map[string]string{"WALLFACER_AGENT": string(sb)},
		Labels:  maps.Clone(run.labels),
		WorkDir: run.dir, Writable: run.writable,
		Cmd: []string{"-p", run.prompt, "--verbose", "--output-format", "stream-json"},
	}
	maps.Copy(spec.Env, run.env)
	if model != "" {
		spec.Env["CLAUDE_CODE_MODEL"] = model
		spec.Cmd = append(spec.Cmd, "--model", model)
	}
	if run.session != "" {
		spec.Cmd = append(spec.Cmd, "--resume", run.session)
	}
	return spec
}

// recordUsage books the tokens and the cost of one run on the task and on the
// turn. A run without any is not booked.
func (r *Runner) recordUsage(taskID uuid.UUID, activity store.SandboxActivity, turn int, out *agentOutput) {
	if out.Usage == (agentUsage{}) && out.TotalCostUSD == 0 {
		return
	}
	if activity == activityTesting {
		activity = store.SandboxActivityTest // the name of test runs in the accounts
	}
	t := r.record(taskID)
	t.check("the use of tokens", t.store.AccumulateSubAgentUsage(t.ctx, taskID, activity, store.TaskUsage{
		InputTokens:          out.Usage.InputTokens,
		OutputTokens:         out.Usage.OutputTokens,
		CacheReadInputTokens: out.Usage.CacheReadInputTokens,
		CacheCreationTokens:  out.Usage.CacheCreationInputTokens,
		CostUSD:              out.TotalCostUSD,
	}))
	t.check("the use of tokens of a turn", t.store.AppendTurnUsage(taskID, store.TurnUsageRecord{
		Turn:                 max(turn, 1),
		Timestamp:            time.Now().UTC(),
		InputTokens:          out.Usage.InputTokens,
		OutputTokens:         out.Usage.OutputTokens,
		CacheReadInputTokens: out.Usage.CacheReadInputTokens,
		CacheCreationTokens:  out.Usage.CacheCreationInputTokens,
		CostUSD:              out.TotalCostUSD,
		StopReason:           out.StopReason,
		Sandbox:              out.ActualSandbox,
		SubAgent:             activity,
	}))
}

// resolveEnvFile returns the path of the env file for an agent,
// guarding against a configured path that has vanished by launch time.
//
// The configured envFile may be overridden (via ENV_FILE / --env-file) to a
// transient location — most notably a mktemp path under /var/folders that
// macOS's periodic tmp-reaper purges after ~3 idle days. A long-idle scheduled
// task that fires after that window would otherwise not start. When the configured path is
// missing but the canonical default (<configDir>/.env) exists, fall back to it.
//
// The fallback only *redirects* to a known-good default; it never silently
// suppresses a configured path, so an unrelated missing env file still reaches
// the backend unchanged (preserving prior pass-through behavior and letting
// the backend surface its own diagnostic). Returns "" only when envFile itself
// is empty.
func (r *Runner) resolveEnvFile() string {
	if r.envFile == "" {
		return ""
	}
	if workspace.FileExists(r.envFile) {
		return r.envFile
	}
	if r.defaultEnvFile != "" && r.defaultEnvFile != r.envFile && workspace.FileExists(r.defaultEnvFile) {
		logger.Runner.Warn("configured env file missing; falling back to default",
			"configured", r.envFile, "fallback", r.defaultEnvFile)
		return r.defaultEnvFile
	}
	return r.envFile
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
	if r.isCancelled(task.ID) {
		return nil, errStopped
	}

	if opts.Name == "" {
		opts.Name = "wallfacer-" + slugifyPrompt(prompt, 30) + "-" + task.ID.String()[:8]
	}
	opts.Live = live
	opts.Breaker = r.launchCB
	opts.Launched = func(h executor.Handle) {
		agent.setStop(func() { _ = h.Kill() }) // never an error
	}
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
