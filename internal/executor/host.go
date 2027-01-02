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

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/procgroup"
	"latere.ai/x/wallfacer/internal/pkg/shell"
	"latere.ai/x/wallfacer/internal/programlogin"
)

// HostBackendConfig configures a HostBackend.
type HostBackendConfig struct {
	// Binaries are the places of programs that are not looked for in PATH.
	Binaries harness.Binaries
	// EnvFile is the file with the settings, which an agent gets as variables. When it is gone at the
	// start of an agent, DefaultEnvFile is read in its place: ENV_FILE can name one among the
	// temporary files, which the system removes after some idle days.
	EnvFile, DefaultEnvFile string
	// AgentNice is the niceness applied to launched agent processes so they and
	// their tool subprocesses yield CPU to the foreground. 0 ⇒ constants.DefaultAgentNice;
	// a negative value disables throttling. See applyAgentPriority.
	AgentNice int
	// MaxAgents caps the number of agent processes that may run concurrently
	// across all callers (regular tasks, test runs, review). 0 ⇒ unlimited. This is
	// the hard ceiling beneath the per-kind admission gates: Launch blocks until a
	// slot frees (honoring the caller's context).
	MaxAgents int
	// Running is the folder with a file for each agent that runs, by which the next server
	// ends what this one leaves behind when it dies, see [EndLeftovers]. Empty ⇒ no files.
	Running string
	// Sessions is the folder with the conversations of the agent that is a part of Wallfacer.
	// Every other program has a place of its own.
	Sessions string
	// Temporary is the folder for files that are needed until an agent has ended, such as its
	// prompt. When it is empty they are in that of the system, where a server that is killed
	// leaves them for good.
	Temporary string
}

// HostBackend runs agents as processes of this computer.
type HostBackend struct {
	binaries  harness.Binaries
	envFile   string        // see HostBackendConfig.EnvFile
	usualFile string        // see HostBackendConfig.DefaultEnvFile
	agentNice int           // resolved niceness passed to applyAgentPriority (0 ⇒ disabled)
	agentSem  chan struct{} // global concurrency budget; nil ⇒ unlimited
	running   string        // see HostBackendConfig.Running
	sessions  string        // see HostBackendConfig.Sessions
	temporary string        // see HostBackendConfig.Temporary

	procMu sync.Mutex
	procs  map[string]*hostHandle // keyed by name
}

// NewHostBackend returns a backend that is ready to launch. A program that is not on this
// computer is no error here: the launch says so.
func NewHostBackend(cfg HostBackendConfig) *HostBackend {
	// Resolve niceness: 0 ⇒ default, negative ⇒ disabled (applyAgentPriority
	// treats 0 as "no change").
	nice := cfg.AgentNice
	switch {
	case nice == 0:
		nice = constants.DefaultAgentNice
	case nice < 0:
		nice = 0
	}
	var sem chan struct{}
	if cfg.MaxAgents > 0 {
		sem = make(chan struct{}, cfg.MaxAgents)
	}
	return &HostBackend{
		binaries:  cfg.Binaries,
		envFile:   cfg.EnvFile,
		usualFile: cfg.DefaultEnvFile,
		agentNice: nice,
		agentSem:  sem,
		running:   cfg.Running,
		sessions:  cfg.Sessions,
		temporary: cfg.Temporary,
		procs:     make(map[string]*hostHandle),
	}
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

// Launch starts the agent and returns once it runs. It waits for a free slot when the
// number of agents is limited.
func (b *HostBackend) Launch(ctx context.Context, spec Spec) (Handle, error) {
	h, ok := harness.Lookup(spec.Harness)
	if !ok {
		return nil, fmt.Errorf("host backend: %q names no harness", spec.Harness)
	}
	if spec.Prompt == "" && spec.SessionID == "" {
		return nil, errors.New("host backend: the agent is asked nothing")
	}
	bin, err := b.binaries.Find(spec.Harness)
	if err != nil {
		return nil, err
	}
	env, err := b.buildChildEnv(ctx, spec, bin)
	if err != nil {
		return nil, err
	}
	release, err := b.acquireSlot(ctx)
	if err != nil {
		return nil, err
	}
	if spec.Permission == harness.PermissionNone {
		empty, remove, err := b.emptyFolder()
		if err != nil {
			release()
			return nil, err
		}
		spec.Cwd, spec.Room = empty, ""
		free := release
		release = func() { remove(); free() }
	}
	if login, ok := harness.LoginOf(spec.Harness); ok {
		spec.Address = login.AddressIn(env)
	}
	spec.Sessions, spec.Temporary = b.sessions, b.temporary
	command, err := h.Launch(spec.Request)
	if err != nil {
		release()
		return nil, fmt.Errorf("host backend: the arguments of %s: %w", spec.Harness, err)
	}
	remove, err := writePrompt(b.temporary, &command)
	if err != nil {
		release()
		return nil, fmt.Errorf("host backend: the prompt for %s: %w", spec.Harness, err)
	}
	over := func() {
		if command.Report != nil {
			command.Report.Discard()
		}
		remove()
		release()
	}
	handle, err := b.start(ctx, spec, bin, command, env, over)
	if err != nil {
		over()
		return nil, err
	}
	return handle, nil
}

// emptyFolder makes a folder for an agent that has all it needs in its prompt. In any other
// one it would read the instructions for agents that lie there.
func (b *HostBackend) emptyFolder() (folder string, remove func(), err error) {
	folder, err = os.MkdirTemp(b.temporary, "wallfacer-answer-*")
	if err != nil {
		return "", nil, fmt.Errorf("make an empty folder for the agent: %w", err)
	}
	return folder, func() {
		if err := os.RemoveAll(folder); err != nil {
			logger.Runner.Warn("the empty folder of an agent stays", "folder", folder, "error", err)
		}
	}, nil
}

// writePrompt writes the file of a command that has one into dir, which only this person can read,
// and adds its path to the arguments. remove removes the file.
func writePrompt(dir string, command *harness.Command) (remove func(), err error) {
	if command.File == "" {
		return func() {}, nil
	}
	file, err := os.CreateTemp(dir, "wallfacer-prompt-*.md")
	if err != nil {
		return nil, err
	}
	remove = func() {
		if err := os.Remove(file.Name()); err != nil {
			logger.Runner.Warn("the file with a prompt stays", "file", file.Name(), "error", err)
		}
	}
	_, err = file.WriteString(command.File)
	if err := errors.Join(err, file.Close()); err != nil {
		remove()
		return nil, err
	}
	command.Args = append(command.Args, file.Name())
	return remove, nil
}

// farewell is how long an agent, and what it has started, may take to put things away once
// it is asked to end.
const farewell = 5 * time.Second

// outputGrace is how long the output of an agent that has ended may stay open.
// A child that it left behind can hold it open for good.
const outputGrace = 2 * time.Second

// start runs bin and follows it to its end. over is called then, and not when it cannot run.
func (b *HostBackend) start(ctx context.Context, spec Spec, bin string, command harness.Command, env []string, over func()) (*hostHandle, error) {
	h := &hostHandle{
		name: spec.Name, task: spec.Task,
		cmd: exec.CommandContext(ctx, bin, command.Args...), stdout: newStream(), stderr: newStream(), done: make(chan struct{}),
	}
	h.cmd.Env, h.cmd.Dir, h.cmd.Stdin = env, spec.Cwd, command.Input
	h.cmd.Stdout, h.cmd.Stderr = h.stdout, h.stderr
	h.cmd.WaitDelay = outputGrace
	var result *resultWriter
	if command.Report != nil {
		result = &resultWriter{out: h.stdout, report: command.Report}
		h.cmd.Stdout = result
	}
	var err error
	if h.group, err = procgroup.Start(h.cmd); err != nil {
		return nil, fmt.Errorf("start host agent: %w", err)
	}
	if h.record, err = Remember(b.running, h.name, h.cmd.Process.Pid); err != nil {
		_ = h.group.Kill() // Wait returns after it, whatever became of it
		_ = h.cmd.Wait()   // the reason is err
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
		}
		h.stdout.end()
		h.stderr.end()
		h.endRest()
		b.procMu.Lock()
		if b.procs[h.name] == h {
			delete(b.procs, h.name)
		}
		b.procMu.Unlock()
		over()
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

// settings returns the values of the settings file as they are now.
func (b *HostBackend) settings() (map[string]string, error) {
	file := b.envFile
	if file == "" {
		return nil, nil
	}
	if !isFile(file) && isFile(b.usualFile) {
		logger.Runner.Warn("the settings file is gone; the agent gets the settings of the usual one", "file", file, "usual", b.usualFile)
		file = b.usualFile
	}
	settings, err := envconfig.ReadRaw(file)
	if err != nil {
		return nil, fmt.Errorf("host backend: read credentials: %w", err)
	}
	return settings, nil
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// buildChildEnv returns os.Environ() with the settings of the computer or spec.Settings merged
// in and spec.Env overlaid on top. spec.Env wins on collision. Of what its program could get in
// to an account with, it has only what [harness.Login.By] decides on. The secrets of the
// server itself are in neither, see [envconfig.IsOwnSecret].
func (b *HostBackend) buildChildEnv(ctx context.Context, spec Spec, bin string) ([]string, error) {
	env := os.Environ()
	settings := spec.Settings
	if settings == nil {
		var err error
		if settings, err = b.settings(); err != nil {
			return nil, err
		}
	}
	login, signsIn := harness.LoginOf(spec.Harness)
	if signsIn {
		env = login.Environment(env, settings, func() harness.Own { return programlogin.Own(ctx, bin, login) })
	}
	for k, v := range settings {
		// What is left out of these was decided against.
		if !signsIn || !slices.Contains(login.Over, k) {
			env = setEnv(env, k, v)
		}
	}
	env = slices.DeleteFunc(env, func(variable string) bool {
		name, _, _ := strings.Cut(variable, "=")
		return envconfig.IsOwnSecret(name)
	})
	for k, v := range spec.Env {
		env = setEnv(env, k, v)
	}
	env = shell.WithoutCaches(env)
	return setEnv(env, "WALLFACER_AGENT", string(spec.Harness)), nil
}

// List returns the agents that run.
func (b *HostBackend) List(_ context.Context) ([]Process, error) {
	b.procMu.Lock()
	defer b.procMu.Unlock()

	out := make([]Process, 0, len(b.procs))
	for name, h := range b.procs {
		out = append(out, Process{Name: name, Task: h.task})
	}
	return out, nil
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

// hostHandle is a Handle backed by an os/exec.Cmd.
type hostHandle struct {
	name   string
	cmd    *exec.Cmd
	group  *procgroup.Group
	record *Record // nil where processes have no marks
	stdout *stream
	stderr *stream
	task   string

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

// Kill asks the process to end, forces it after farewell, and does not wait for it.
func (h *hostHandle) Kill() error {
	select {
	case <-h.done:
	default:
		h.killOnce.Do(h.signalAndEscalate)
	}
	return nil
}

// signalAndEscalate sends SIGTERM, waits for farewell, then sends SIGKILL if the process is
// still running. Runs in a goroutine so Kill() stays non-blocking. When the
// graceful signal cannot be delivered (Windows accepts only Kill, so Signal
// returns an error) there is no point waiting out the grace period, so
// escalate to a hard kill immediately.
func (h *hostHandle) signalAndEscalate() {
	// Signal the whole process group, not just the leader: under Setpgid the
	// agent's tool subprocesses (builds, test runners) are group members, and
	// signaling only the leader would orphan them.
	if err := h.group.Signal(syscall.SIGTERM); err != nil {
		_ = h.group.Kill()
		return
	}
	go func() {
		timer := time.NewTimer(farewell)
		defer timer.Stop()
		select {
		case <-h.done:
			// Wait() returned — process already reaped, nothing to escalate.
		case <-timer.C:
			// Grace period elapsed without the process exiting. The group kill
			// is safe against a race with Wait reaping the child.
			_ = h.group.Kill()
		}
	}()
}

// endRest ends what the agent has left running, so that nobody but the next agent changes
// the files that it worked on.
func (h *hostHandle) endRest() {
	if h.record == nil {
		_ = h.group.Kill() // fails when nothing is left
		return
	}
	if err := h.record.End(); err != nil {
		logger.Runner.Warn("something that an agent has started may still run", "agent", h.name, "error", err)
	}
}

// Compile-time interface checks.
var (
	_ Backend = (*HostBackend)(nil)
	_ Handle  = (*hostHandle)(nil)
)
