// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/circuitbreaker"
	"latere.ai/x/pkg/metrics"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/atwork"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/flow"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/hookfile"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/bell"
	"latere.ai/x/wallfacer/internal/pkg/envvar"
	"latere.ai/x/wallfacer/internal/pkg/inflight"
	"latere.ai/x/wallfacer/internal/pkg/keylock"
	"latere.ai/x/wallfacer/internal/pkg/livelog"
	"latere.ai/x/wallfacer/internal/pkg/yamlwatch"
	"latere.ai/x/wallfacer/internal/preview"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
)

// oneOrMore reads a number for which 0 and less have no meaning.
func oneOrMore(text string) (int, error) {
	n, err := strconv.Atoi(text)
	if err == nil && n < 1 {
		err = fmt.Errorf("%d is less than 1", n)
	}
	return n, err
}

// ListProcesses describes the agents that run.
func (r *Runner) ListProcesses() ([]executor.Process, error) {
	return r.backend.List(context.Background())
}

// TaskLogReader reads what the agents that work on the task print, from the
// start of the current turn. It is nil when none works.
func (r *Runner) TaskLogReader(taskID uuid.UUID) *livelog.Reader {
	if logs, ok := r.working.logs(taskID); ok {
		return logs.printed.NewReader()
	}
	return nil
}

// TaskEventsReader reads what these agents do, see [harness.ReadEvents].
func (r *Runner) TaskEventsReader(taskID uuid.UUID) *livelog.Reader {
	if logs, ok := r.working.logs(taskID); ok {
		return logs.events.NewReader()
	}
	return nil
}

// RunnerConfig holds all configuration needed to construct a Runner.
//
//nolint:revive // name stutters but renaming would be too invasive
type RunnerConfig struct {
	EnvFile string
	// DefaultEnvFile is the canonical config env file (typically
	// <configDir>/.env). It is used as a fallback when EnvFile is set to an
	// override path that has gone missing when an agent starts — e.g. a
	// mktemp path under /var/folders that macOS's tmp-reaper purges after a few
	// idle days, which otherwise makes long-idle scheduled tasks fail. Empty disables
	// the fallback.
	DefaultEnvFile   string
	Workspaces       []string // workspace directory paths
	WorktreesDir     string
	Binaries         harness.Binaries // places of the programs of harnesses that are not looked for in PATH
	AgentNice        int              // niceness for agent processes (0 ⇒ default, negative disables)
	MaxAgents        int              // global concurrent agent-process budget (0 ⇒ unlimited)
	Silence          time.Duration    // how long an agent may print nothing before it is ended (0 ⇒ for good)
	TmpDir           string           // for what is needed only while an agent works, see executor.HostBackendConfig.Temporary
	RunningDir       string           // see executor.HostBackendConfig.Running
	SessionsDir      string           // see executor.HostBackendConfig.Sessions
	Prompts          *prompts.Manager // prompt template manager; nil = use prompts.Default
	WorkspaceManager *workspace.Manager
	Host             Host        // where work gets pull requests; nil when nowhere
	Rules            *rules.Book // of the organization that this computer has joined, if any
	// Hosted says whether the agent at latere.ai can work in WorktreesDir; nil when it never can.
	Hosted    func() harness.Hosted
	HookFiles *hookfile.Book    // what the person has answered to the hooks of repositories; nil when nothing
	Reg       *metrics.Registry // optional metrics registry; nil disables metric collection
	// AgentsDir and FlowsDir have the agents and the workflows that a person has written, one in
	// each *.yaml. Without a folder there are only those that come with the program.
	AgentsDir, FlowsDir string
}

// Runner has agents work on tasks. It manages their worktrees, their processes
// and the commit pipeline.
type Runner struct {
	fixed            home // the only workspace of a runner without a workspace manager
	envFile          string
	entered          *envconfig.Settings // that are tried in the place of those of envFile, see CheckAccount
	defaultEnvFile   string              // fallback env file when envFile goes missing (see RunnerConfig.DefaultEnvFile)
	worktreesDir     string
	tmpDir           string
	workspaceManager *workspace.Manager
	host             Host                     // nil when work can have no pull request
	rules            *rules.Book              // nil when no rules can hold here
	hosted           func() harness.Hosted    // see RunnerConfig.Hosted
	hookFiles        *hookfile.Book           // see RunnerConfig.HookFiles
	binaries         harness.Binaries         // see RunnerConfig.Binaries
	promptsMgr       *prompts.Manager         // prompt template manager
	copies           keylock.Locks[uuid.UUID] // for the working copies of each task
	making           keylock.Locks[uuid.UUID] // for the hooks that make the copies of each task ready
	uses             uses                     // of their files, outside of a run
	line             line                     // the accepted work and its turn to land
	syncs            syncs                    // the repositories that are being synced
	changed          changedFiles             // what the tasks have changed
	working          workingAgents            // the agents that work on a task right now
	hooking          hooking                  // the hooks that run right now
	after            afterwards               // the turns of those that come after a landing or a release
	summaries        keylock.Locks[uuid.UUID] // for the summary of each task
	launchCB         *circuitbreaker.Breaker  // circuit breaker for launches of task agents
	backend          executor.Backend         // starts the agents
	maxAgents        int                      // how many of them run at once; the backend makes the others wait
	silence          time.Duration            // see RunnerConfig.Silence
	previews         *preview.Previews
	atWork           *atwork.Agents
	backgroundWg     inflight.Group // tracks fire-and-forget background goroutines
	stopReasonMu     sync.RWMutex
	onStopReason     func(taskID uuid.UUID, stopReason string)

	shutdownOnce   sync.Once // ensures Shutdown runs at most once
	shutdownCtx    context.Context
	shutdownCancel context.CancelFunc
	reg            *metrics.Registry // optional; nil disables metric collection

	// agents and flows are the built-in roles and flows merged with the user's
	// files in agentsDir and flowsDir. The folder watchers and the API reload
	// them while tasks and handlers read.
	agents    *catalog[agents.Registry]
	agentsDir string
	flows     *catalog[flow.Registry]
	flowsDir  string
	defined   bell.Bell // a change of either
}

// Previews returns the apps that run in the working copies and in the folders.
func (r *Runner) Previews() *preview.Previews { return r.previews }

// AtWork returns the agents that work.
func (r *Runner) AtWork() *atwork.Agents { return r.atWork }

// pieceOf returns a task as what an agent works at.
func (r *Runner) pieceOf(task uuid.UUID) atwork.Piece {
	return atwork.Piece{Kind: atwork.Task, ID: task.String(), Workspace: r.homeOf(task).id}
}

// LaunchBreakerAllow reports whether an agent could be started now. After
// launches failed again and again it is false for some time, and then true for
// a trial, which the next launch takes. Asking does not take it.
func (r *Runner) LaunchBreakerAllow() bool {
	return r.launchCB.Admits()
}

// LaunchBreakerOpen reports whether agents failed to start again and again and
// none has started since.
func (r *Runner) LaunchBreakerOpen() bool {
	return r.launchCB.State() != circuitbreaker.Closed
}

// LaunchBreakerState returns the state of the circuit breaker
// ("closed", "open", or "half-open").
func (r *Runner) LaunchBreakerState() string {
	return r.launchCB.State().String()
}

// LaunchBreakerFailures returns the number of launches that failed in a
// row.
func (r *Runner) LaunchBreakerFailures() int {
	return r.launchCB.Failures()
}

// PendingGoroutines returns a sorted slice of labels for all background
// goroutines that have been started but not yet completed.
func (r *Runner) PendingGoroutines() []string {
	return r.backgroundWg.Pending()
}

// SetStopReasonHandler registers a callback that is notified when a non-terminal
// stop_reason is encountered (for example max_tokens).
func (r *Runner) SetStopReasonHandler(fn func(taskID uuid.UUID, stopReason string)) {
	r.stopReasonMu.Lock()
	r.onStopReason = fn
	r.stopReasonMu.Unlock()
}

// notifyStopReason invokes the registered stop-reason callback (if any) under
// a read lock. Used to inform handlers when max_tokens triggers auto-continue.
func (r *Runner) notifyStopReason(taskID uuid.UUID, stopReason string) {
	r.stopReasonMu.RLock()
	fn := r.onStopReason
	r.stopReasonMu.RUnlock()
	if fn != nil {
		fn(taskID, stopReason)
	}
}

// Shutdown waits for all tracked background goroutines to complete before
// returning. Call this after the HTTP server has stopped accepting new requests
// to ensure that oversight generation, title generation, and other
// fire-and-forget work finishes before the process exits.
// Agents at work are stopped. Their tasks stay in progress in the store, and the
// next start of the server recovers them. Further calls do nothing.
func (r *Runner) Shutdown() {
	r.shutdownOnce.Do(func() {
		r.shutdownCancel()
		r.previews.Close()

		done := make(chan struct{})
		go func() {
			r.backgroundWg.Wait()
			close(done)
		}()

		ticker := time.NewTicker(3 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				if pending := r.backgroundWg.Pending(); len(pending) > 0 {
					logger.Main.Info("shutdown waiting for background goroutines", "pending", strings.Join(pending, ", "))
				}
			}
		}
	})
}

// RunBackground starts the agent of a task that is in progress and returns at
// once. See [Runner.Run].
func (r *Runner) RunBackground(taskID uuid.UUID) {
	r.taskBackground("run", taskID, func() { r.Run(taskID) })
}

// HooksBackground runs the hooks of finished work and returns at once. See [Runner.RunHooks].
func (r *Runner) HooksBackground(taskID uuid.UUID, again string) {
	r.taskBackground("run", taskID, func() { r.RunHooks(taskID, again) })
}

// ReviewBackground has other agents review finished work and returns at once. See
// [Runner.RunReview].
func (r *Runner) ReviewBackground(taskID uuid.UUID, method hooks.Method) {
	r.taskBackground("run", taskID, func() { r.RunReview(taskID, method) })
}

// taskBackground runs fn for a task on a goroutine that Shutdown waits for,
// and keeps the task's workspace open until fn returns. After the shutdown has
// begun it does nothing.
func (r *Runner) taskBackground(label string, taskID uuid.UUID, fn func()) {
	if r.shutdownCtx.Err() != nil {
		return
	}
	release := r.holdHome(taskID)
	r.backgroundWg.Go(label+":"+taskID.String()[:8], func() {
		defer release()
		fn()
	})
}

// SyncWorktreesBackground launches SyncWorktrees in a goroutine that Shutdown
// waits for, and then calls onDone.
func (r *Runner) SyncWorktreesBackground(taskID uuid.UUID, prevStatus store.TaskStatus, onDone ...func()) {
	r.taskBackground("sync", taskID, func() {
		r.SyncWorktrees(taskID, prevStatus)
		for _, fn := range onDone {
			fn()
		}
	})
}

// GenerateOversightBackground launches GenerateOversight in a goroutine
// that Shutdown waits for.
func (r *Runner) GenerateOversightBackground(taskID uuid.UUID) {
	r.taskBackground("oversight", taskID, func() { r.GenerateOversight(taskID) })
}

// GenerateTitleBackground launches GenerateTitle in a goroutine that Shutdown
// waits for.
func (r *Runner) GenerateTitleBackground(taskID uuid.UUID, prompt string) {
	r.taskBackground("title", taskID, func() { r.GenerateTitle(taskID, prompt) })
}

// NewRunner constructs a Runner from the given store and config. The returned
// Runner is ready for use: it has an initialized circuit breaker and
// a backend. Call Shutdown to wait for background work.
func NewRunner(s *store.Store, cfg RunnerConfig) *Runner {
	mgr := cfg.Prompts
	if mgr == nil {
		mgr = prompts.Default
	}
	r := &Runner{
		fixed:            home{store: s, folders: cfg.Workspaces},
		envFile:          cfg.EnvFile,
		defaultEnvFile:   cfg.DefaultEnvFile,
		worktreesDir:     cfg.WorktreesDir,
		hosted:           cfg.Hosted,
		tmpDir:           cfg.TmpDir,
		binaries:         cfg.Binaries,
		promptsMgr:       mgr,
		workspaceManager: cfg.WorkspaceManager,
		host:             cfg.Host,
		rules:            cfg.Rules,
		hookFiles:        cfg.HookFiles,
		silence:          cfg.Silence,
		previews:         preview.New(),
		atWork:           atwork.New(),
	}
	agentsDir, flowsDir := cfg.AgentsDir, cfg.FlowsDir
	var err error
	r.agents, err = newCatalog(func() (*agents.Registry, error) { return agents.NewMergedRegistry(agentsDir) }, agents.NewBuiltinRegistry(), r.defined.Ring)
	if err != nil {
		logger.Runner.Warn("agents: user dir load failed, using built-in registry", "dir", agentsDir, "error", err)
	}
	r.agentsDir = agentsDir
	r.flows, err = newCatalog(func() (*flow.Registry, error) { return flow.NewMergedRegistry(flowsDir) }, flow.NewBuiltinRegistry(), r.defined.Ring)
	if err != nil {
		logger.Runner.Warn("flows: user dir load failed, using built-in registry", "dir", flowsDir, "error", err)
	}
	r.flowsDir = flowsDir
	r.shutdownCtx, r.shutdownCancel = context.WithCancel(context.Background())

	// Watch user-authored directories so edits made directly on
	// disk (outside the HTTP API) take effect without a restart.
	// Reload failures are logged but don't fault startup; the
	// registry simply keeps its previous state.
	if _, err := yamlwatch.Watch(r.shutdownCtx, "agents", agentsDir, func() {
		if err := r.ReloadAgents(); err != nil {
			logger.Runner.Warn("agents watcher: reload failed", "error", err)
		}
	}); err != nil {
		logger.Runner.Warn("agents watcher: setup failed", "dir", agentsDir, "error", err)
	}
	if _, err := yamlwatch.Watch(r.shutdownCtx, "flow", flowsDir, func() {
		if err := r.ReloadFlows(); err != nil {
			logger.Runner.Warn("flows watcher: reload failed", "error", err)
		}
	}); err != nil {
		logger.Runner.Warn("flows watcher: setup failed", "dir", flowsDir, "error", err)
	}

	// The circuit breaker for launches of task agents.
	// Defaults: 5 consecutive failures trip the breaker; it stays open for
	// 30 s before allowing a single probe (half-open).
	// Both values can be overridden via environment variables.
	cbThreshold := envvar.Or("WALLFACER_CONTAINER_CB_THRESHOLD", constants.DefaultCBThreshold, oneOrMore)
	cbOpenSec := envvar.Or("WALLFACER_CONTAINER_CB_OPEN_SECONDS", 30, oneOrMore)
	r.launchCB = circuitbreaker.New(cbThreshold, time.Duration(cbOpenSec)*time.Second)
	r.backend = executor.NewHostBackend(executor.HostBackendConfig{
		Binaries: cfg.Binaries, AgentNice: cfg.AgentNice, MaxAgents: cfg.MaxAgents, Running: cfg.RunningDir, Sessions: cfg.SessionsDir, Temporary: cfg.TmpDir,
	})
	r.maxAgents = cfg.MaxAgents
	r.reg = cfg.Reg

	if r.workspaceManager != nil {
		r.workspaceManager.OnDelete(r.discardWork)
	}
	return r
}

// AgentsRegistry returns the merged built-in + user-authored agent
// registry the runner uses for flow dispatch. Exposed so the HTTP
// handler's /api/agents endpoints read the same catalog the runner
// executes against.
func (r *Runner) AgentsRegistry() *agents.Registry {
	return r.agents.get()
}

// AgentsDir returns the filesystem directory where user-authored
// agent YAML files live. Exposed so /api/agents write handlers can
// target the same directory the runner scans on startup.
func (r *Runner) AgentsDir() string {
	return r.agentsDir
}

// ReloadAgents reads the user's agents folder again. When a file in it cannot
// be read, the catalog loaded before stays and the error names the file.
func (r *Runner) ReloadAgents() error {
	return r.agents.reload()
}

// FlowsRegistry returns the merged built-in + user-authored flow
// registry the dispatcher reads at Run time.
func (r *Runner) FlowsRegistry() *flow.Registry {
	return r.flows.get()
}

// FlowsDir returns the filesystem directory where user-authored
// flow YAML files live.
func (r *Runner) FlowsDir() string {
	return r.flowsDir
}

// ReloadFlows reads the user's flows folder again, with the same promise as
// ReloadAgents.
func (r *Runner) ReloadFlows() error {
	return r.flows.reload()
}

// WatchDefinitions returns a channel that is told when there are other agents or flows, until
// stop is called.
func (r *Runner) WatchDefinitions() (changed <-chan struct{}, stop func()) {
	return r.defined.Watch()
}

// EnvFile returns the path to the env file with the settings of agents.
func (r *Runner) EnvFile() string {
	return r.envFile
}

// WorktreesDir returns the directory where task worktrees are created.
func (r *Runner) WorktreesDir() string {
	return r.worktreesDir
}

// Prompts returns the prompt template Manager used by this runner.
func (r *Runner) Prompts() *prompts.Manager {
	return r.promptsMgr
}

// MaxAgents returns how many agents run at once in the whole server, 0 for any
// number.
func (r *Runner) MaxAgents() int { return r.maxAgents }

// SandboxBackend returns the backend that starts the agents.
func (r *Runner) SandboxBackend() executor.Backend {
	return r.backend
}

// StopAgents asks the agents that work on the task to end. It does nothing
// when none runs. A task that is still in progress then goes on with the
// messages that wait, or waits for its person when there are none.
func (r *Runner) StopAgents(taskID uuid.UUID) { r.working.stop(taskID) }
