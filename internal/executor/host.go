// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package executor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
)

// requestFromClaudeSpec translates a runner-built ContainerSpec (whose Cmd
// holds the legacy `-p ... --verbose --output-format stream-json [--model
// m] [--resume sid]` shape) into the canonical harness.Request. This shim
// exists so the harness owns the wire knowledge; once upstream callers pass
// Request directly to Launch, the function disappears.
func requestFromClaudeSpec(spec ContainerSpec) harness.Request {
	var req harness.Request
	cmd := spec.Cmd
	for i := 0; i < len(cmd); i++ {
		switch cmd[i] {
		case "-p":
			if i+1 < len(cmd) {
				req.Prompt = cmd[i+1]
				i++
			}
		case "--model", "-m":
			if i+1 < len(cmd) {
				req.Model = cmd[i+1]
				i++
			}
		case "--resume":
			if i+1 < len(cmd) {
				req.SessionID = cmd[i+1]
				i++
			}
		}
	}
	return req
}

// HostBackendConfig configures a HostBackend. Empty binary paths trigger a
// $PATH lookup; tests use explicit paths to inject a fake agent.
type HostBackendConfig struct {
	ClaudeBinary   string // path to `claude` CLI; empty ⇒ exec.LookPath
	CodexBinary    string // path to `codex` CLI;  empty ⇒ exec.LookPath
	CursorBinary   string // path to `cursor-agent` CLI; empty ⇒ exec.LookPath
	OpenCodeBinary string // path to `opencode` CLI; empty ⇒ exec.LookPath
	PiBinary       string // path to `pi` CLI; empty ⇒ exec.LookPath
	// AgentNice is the niceness applied to launched agent processes so they and
	// their tool subprocesses yield CPU to the foreground. 0 ⇒ DefaultAgentNice;
	// a negative value disables throttling. See applyAgentPriority.
	AgentNice int
	// MaxAgents caps the number of agent processes that may run concurrently
	// across all callers (regular tasks, test runs, review). 0 ⇒ unlimited. This is
	// the hard ceiling beneath the per-kind admission gates: Launch blocks until a
	// slot frees (honoring the caller's context).
	MaxAgents int
}

// DefaultAgentNice is the niceness used when HostBackendConfig.AgentNice is unset
// (zero). Lowered enough that agent work yields to interactive foreground apps
// without being fully starved.
const DefaultAgentNice = 10

// HostBackend runs the agent CLI directly as a host process — no container.
// It reinterprets ContainerSpec fields as host semantics:
//
//   - spec.Env["WALLFACER_AGENT"] selects the binary (claude or codex).
//   - spec.EnvFile is parsed and merged into cmd.Env.
//   - spec.Env is overlaid on top (wins on collision).
//   - spec.WorkDir becomes cmd.Dir and MUST be an absolute host path;
//     a leftover container path (/workspace/...) is rejected so bugs in
//     the caller's path translation fail fast instead of silently running
//     in the wrong directory.
//
// spec.CPUs / spec.Memory / spec.Network / spec.Entrypoint / spec.Volumes /
// spec.Labels are ignored by this backend (labels are surfaced via
// ContainerInfo.TaskID on List()).
type HostBackend struct {
	binaries  map[harness.ID]string // empty path: not found when the server started
	agentNice int                   // resolved niceness passed to applyAgentPriority (0 ⇒ disabled)
	agentSem  chan struct{}         // global concurrency budget; nil ⇒ unlimited

	procMu sync.Mutex
	procs  map[string]*hostHandle // keyed by container name
}

// commands names the CLI of each harness that runs as a process, and the
// variable that names another place for it.
var commands = map[harness.ID]MissingBinaryError{
	harness.Claude:   {"claude", "WALLFACER_HOST_CLAUDE_BINARY"},
	harness.Codex:    {"codex", "WALLFACER_HOST_CODEX_BINARY"},
	harness.Cursor:   {"cursor-agent", "WALLFACER_HOST_CURSOR_BINARY"},
	harness.OpenCode: {"opencode", "WALLFACER_HOST_OPENCODE_BINARY"},
	harness.Pi:       {"pi", "WALLFACER_HOST_PI_BINARY"},
}

// NewHostBackend resolves binaries best-effort and returns a HostBackend
// ready to Launch. An unresolved binary becomes an empty path: Launch then
// fails with a clear "not resolved" error (see binaryFor) rather than
// blocking construction. This keeps the runner constructible — and testable
// — on hosts without the agent CLI installed; `wallfacer run` enforces claude
// availability up front via RequireClaude.
func NewHostBackend(cfg HostBackendConfig) (*HostBackend, error) {
	binaries := map[harness.ID]string{}
	for id, explicit := range map[harness.ID]string{
		harness.Claude: cfg.ClaudeBinary, harness.Codex: cfg.CodexBinary, harness.Cursor: cfg.CursorBinary,
		harness.OpenCode: cfg.OpenCodeBinary, harness.Pi: cfg.PiBinary,
	} {
		binaries[id], _ = ResolveBinary(explicit, commands[id].Command) // Launch reports the missing one
	}
	// Resolve niceness: 0 ⇒ default, negative ⇒ disabled (applyAgentPriority
	// treats 0 as "no change").
	nice := cfg.AgentNice
	switch {
	case nice == 0:
		nice = DefaultAgentNice
	case nice < 0:
		nice = 0
	}
	var sem chan struct{}
	if cfg.MaxAgents > 0 {
		sem = make(chan struct{}, cfg.MaxAgents)
	}
	return &HostBackend{
		binaries:  binaries,
		agentNice: nice,
		agentSem:  sem,
		procs:     make(map[string]*hostHandle),
	}, nil
}

// acquireSlot reserves a global agent-budget slot, blocking until one frees or
// ctx is cancelled. The returned release frees the slot exactly once; when the
// budget is unlimited (agentSem nil) it reserves nothing and release is a no-op.
func (b *HostBackend) acquireSlot(ctx context.Context) (func(), error) {
	if b.agentSem == nil {
		return func() {}, nil
	}
	select {
	case b.agentSem <- struct{}{}:
		var once sync.Once
		return func() { once.Do(func() { <-b.agentSem }) }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// RequireClaude verifies that the claude binary can be resolved. The error says
// how to get it, so that `wallfacer run` can stop at startup with a message the
// user can act on.
func RequireClaude(explicit string) error {
	if _, err := ResolveBinary(explicit, "claude"); err != nil {
		return fmt.Errorf("%w; install it with 'npm i -g @anthropic-ai/claude-code' or set WALLFACER_HOST_CLAUDE_BINARY to its path", err)
	}
	return nil
}

// ResolveBinary returns the path of an agent CLI: the explicit path when there
// is one, otherwise where name is found in PATH.
func ResolveBinary(explicit, name string) (string, error) {
	if explicit != "" {
		if _, err := os.Stat(explicit); err != nil {
			return "", fmt.Errorf("%s binary not found at %q: %w", name, explicit, err)
		}
		return explicit, nil
	}
	path, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("%s binary not found in PATH", name)
	}
	return path, nil
}

// MissingBinaryError is why an agent was not launched: its command was not found
// when the backend was made.
type MissingBinaryError struct {
	Command string // what was looked for in PATH
	Setting string // the variable that names another place
}

func (e *MissingBinaryError) Error() string { return e.Command + " binary not resolved" }

// Launch starts the agent that spec.Env["WALLFACER_AGENT"] names and returns
// once it runs. It waits for a free slot when the number of agents is limited.
func (b *HostBackend) Launch(ctx context.Context, spec ContainerSpec) (Handle, error) {
	agentStr := spec.Env["WALLFACER_AGENT"]
	agent, ok := harness.ParseID(agentStr)
	if !ok {
		return nil, fmt.Errorf("host backend: spec.Env[WALLFACER_AGENT] is missing or unknown (got %q)", agentStr)
	}
	if harness.InProcess(agent) {
		return nil, fmt.Errorf("host backend: unsupported agent %q", agent)
	}
	// Reject container paths early: a leftover /workspace/<basename> here
	// would run the agent in the wrong directory and produce confusing diffs.
	if strings.HasPrefix(spec.WorkDir, "/workspace/") || spec.WorkDir == "/workspace" {
		return nil, fmt.Errorf("host backend: WorkDir %q is a container path; runner must translate to a host path", spec.WorkDir)
	}
	bin := b.binaries[agent]
	if bin == "" {
		missing := commands[agent]
		return nil, &missing
	}
	env, err := b.buildChildEnv(spec)
	if err != nil {
		return nil, err
	}
	release, err := b.acquireSlot(ctx)
	if err != nil {
		return nil, err
	}
	argv, reader, err := agentCommand(agent, spec, env)
	if err != nil {
		release()
		return nil, err
	}
	h, err := b.start(ctx, spec, bin, argv, env, reader, release)
	if err != nil {
		if reader != nil {
			reader.discard()
		}
		release()
		return nil, err
	}
	return h, nil
}

// agentCommand returns the arguments of the agent's CLI for spec, and what
// gathers the result of an agent that prints none.
func agentCommand(agent harness.ID, spec ContainerSpec, env []string) ([]string, resultReader, error) {
	req := requestFromClaudeSpec(spec)
	if req.Prompt == "" && agent != harness.Claude {
		return nil, nil, fmt.Errorf("host backend: %s launch requires a -p <prompt> argument in spec.Cmd", agent)
	}
	switch agent {
	case harness.Codex:
		if req.Model == "" {
			req.Model = lookupEnv(env, "CODEX_DEFAULT_MODEL")
		}
	case harness.OpenCode:
		// Without the full permission the CLI waits for an approval that nobody
		// can give.
		req.Permission = harness.PermissionFull
		req.Cwd = spec.WorkDir
	case harness.Cursor, harness.Pi:
		req.Permission = harness.PermissionFull
	}
	h, _ := harness.Lookup(agent)
	argv, _, err := h.BuildArgv(req)
	if err != nil {
		return nil, nil, fmt.Errorf("host backend: %s argv: %w", agent, err)
	}
	switch agent {
	case harness.Codex:
		result, err := newCodexResult()
		if err != nil {
			return nil, nil, err
		}
		// The prompt is the last argument.
		return slices.Insert(argv, len(argv)-1, "--output-last-message", result.lastMessageFile()), result, nil
	case harness.OpenCode:
		return argv, newOpenCodeResult(), nil
	}
	return argv, nil, nil
}

// outputGrace is how long the output of an agent that has ended may stay open.
// A child that it left behind can hold it open for good.
const outputGrace = 2 * time.Second

// start runs bin and follows it to its end. release is called when it is over.
func (b *HostBackend) start(ctx context.Context, spec ContainerSpec, bin string, argv, env []string, reader resultReader, release func()) (*hostHandle, error) {
	h := &hostHandle{
		name: spec.Name, taskID: spec.Labels["wallfacer.task.id"],
		cmd: exec.CommandContext(ctx, bin, argv...), stdout: newStream(), stderr: newStream(), done: make(chan struct{}),
	}
	h.cmd.Env, h.cmd.Dir = env, spec.WorkDir
	h.cmd.Stdout, h.cmd.Stderr = h.stdout, h.stderr
	h.cmd.WaitDelay = outputGrace
	var result *resultWriter
	if reader != nil {
		result = &resultWriter{out: h.stdout, reader: reader}
		h.cmd.Stdout = result
	}
	configureProcessGroup(h.cmd)
	if err := h.cmd.Start(); err != nil {
		return nil, fmt.Errorf("start host agent: %w", err)
	}
	applyAgentPriority(h.cmd.Process.Pid, b.agentNice)
	b.procMu.Lock()
	b.procs[h.name] = h
	b.procMu.Unlock()

	go func() {
		h.code, h.err = exitOf(h.cmd, h.cmd.Wait())
		if result != nil {
			result.finish()
			reader.discard()
		}
		h.stdout.end()
		h.stderr.end()
		b.procMu.Lock()
		if b.procs[h.name] == h {
			delete(b.procs, h.name)
		}
		b.procMu.Unlock()
		release()
		close(h.done)
	}()
	return h, nil
}

// exitOf turns the error of cmd.Wait into an exit code. Only what is no exit of
// the process stays an error.
func exitOf(cmd *exec.Cmd, err error) (int, error) {
	if _, exited := errors.AsType[*exec.ExitError](err); exited || errors.Is(err, exec.ErrWaitDelay) {
		return cmd.ProcessState.ExitCode(), nil
	}
	if err != nil {
		return -1, err
	}
	return 0, nil
}

// buildChildEnv returns os.Environ() with spec.EnvFile values merged in
// and spec.Env overlaid on top. spec.Env wins on collision.
func (b *HostBackend) buildChildEnv(spec ContainerSpec) ([]string, error) {
	env := os.Environ()
	if spec.EnvFile != "" {
		fromFile, err := envconfig.ReadRaw(spec.EnvFile)
		if err != nil {
			return nil, fmt.Errorf("host backend: read credentials: %w", err)
		}
		for k, v := range fromFile {
			env = setEnv(env, k, v)
		}
	}
	for k, v := range spec.Env {
		env = setEnv(env, k, v)
	}
	return env, nil
}

// List returns info about the host processes currently tracked by the
// backend. Image is reported as "host" so the container monitor UI can
// distinguish these from podman-managed containers.
func (b *HostBackend) List(_ context.Context) ([]ContainerInfo, error) {
	b.procMu.Lock()
	defer b.procMu.Unlock()

	out := make([]ContainerInfo, 0, len(b.procs))
	for name, h := range b.procs {
		out = append(out, ContainerInfo{
			ID:     shortName(name),
			Name:   name,
			TaskID: h.taskID,
			Image:  "host",
			State:  "running",
			Status: fmt.Sprintf("Host PID %d", h.cmd.Process.Pid),
		})
	}
	return out, nil
}

// shortName returns a short identifier for display; mirrors the short-ID
// convention used elsewhere.
func shortName(name string) string {
	if len(name) <= 12 {
		return name
	}
	return name[len(name)-12:]
}

// setEnv returns env with key=value, replacing any existing entry.
func setEnv(env []string, key, value string) []string {
	prefix := key + "="
	for i, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			env[i] = key + "=" + value
			return env
		}
	}
	return append(env, key+"="+value)
}

// lookupEnv returns the value of key in env, or "".
func lookupEnv(env []string, key string) string {
	for _, kv := range env {
		if value, ok := strings.CutPrefix(kv, key+"="); ok {
			return value
		}
	}
	return ""
}

// hostHandle is a Handle backed by an os/exec.Cmd.
type hostHandle struct {
	name   string
	cmd    *exec.Cmd
	stdout *stream
	stderr *stream
	taskID string

	killOnce sync.Once     // ensures SIGTERM→SIGKILL escalation runs at most once
	done     chan struct{} // closed when the process has ended and code and err are set
	code     int
	err      error
}

func (h *hostHandle) Stdout() io.ReadCloser { return h.stdout }
func (h *hostHandle) Stderr() io.ReadCloser { return h.stderr }
func (h *hostHandle) Name() string          { return h.name }

// Wait returns the exit code once the process has ended. An exit code other
// than 0 is no error.
func (h *hostHandle) Wait() (int, error) {
	<-h.done
	return h.code, h.err
}

// Kill asks the process to end, forces it after 5 s, and does not wait for it.
func (h *hostHandle) Kill() error {
	select {
	case <-h.done:
	default:
		h.killOnce.Do(h.signalAndEscalate)
	}
	return nil
}

// signalAndEscalate sends SIGTERM, waits 5 s, then SIGKILL if the process is
// still running. Runs in a goroutine so Kill() stays non-blocking. When the
// graceful signal cannot be delivered (Windows accepts only Kill, so Signal
// returns an error) there is no point waiting out the grace period, so
// escalate to a hard kill immediately.
func (h *hostHandle) signalAndEscalate() {
	// Signal the whole process group, not just the leader: under Setpgid the
	// agent's tool subprocesses (builds, test runners) are group members, and
	// signaling only the leader would orphan them.
	if err := terminateGroupSignal(h.cmd, syscall.SIGTERM); err != nil {
		_ = terminateGroupKill(h.cmd)
		return
	}
	go func() {
		timer := time.NewTimer(5 * time.Second)
		defer timer.Stop()
		select {
		case <-h.done:
			// Wait() returned — process already reaped, nothing to escalate.
		case <-timer.C:
			// Grace period elapsed without the process exiting. The group kill
			// is safe against a race with Wait reaping the child.
			_ = terminateGroupKill(h.cmd)
		}
	}()
}

// Compile-time interface checks.
var (
	_ Backend = (*HostBackend)(nil)
	_ Handle  = (*hostHandle)(nil)
)
