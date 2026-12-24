// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/authkit/jwt"
	"latere.ai/x/pkg/circuitbreaker"
	"latere.ai/x/pkg/envutil"
	"latere.ai/x/pkg/metrics"
	"latere.ai/x/pkg/syncmap"
	"latere.ai/x/pkg/trackedwg"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/flow"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/livelog"
	"latere.ai/x/wallfacer/internal/pkg/yamlwatch"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
)

// ListContainers returns structured info for each wallfacer container known
// to the sandbox backend. Supports both Podman and Docker JSON output formats.
func (r *Runner) ListContainers() ([]executor.ContainerInfo, error) {
	return r.backend.List(context.Background())
}

// ContainerName returns the active container name for a task.
// It first checks the in-memory map populated when a container is launched,
// then falls back to scanning the container list and matching by task ID label.
// Returns an empty string if no container is found.
func (r *Runner) ContainerName(taskID uuid.UUID) string {
	if name, ok := r.taskContainers.Get(taskID); ok {
		return name
	}
	// Fallback: search all wallfacer containers by label.
	containers, err := r.ListContainers()
	if err != nil {
		return ""
	}
	for _, c := range containers {
		if c.TaskID == taskID.String() {
			return c.Name
		}
	}
	return ""
}

// TaskLogReader returns a new liveLogReader for the currently-running turn
// of the given task. Returns nil when no live log is active (the task is
// between turns or not running). Each call returns an independent reader
// positioned at the start of the current turn's output.
func (r *Runner) TaskLogReader(taskID uuid.UUID) *livelog.Reader {
	ll, ok := r.liveLogs.Load(taskID)
	if !ok {
		return nil
	}
	return ll.NewReader()
}

// RunnerConfig holds all configuration needed to construct a Runner.
//
//nolint:revive // name stutters but renaming would be too invasive
type RunnerConfig struct {
	Command string
	EnvFile string
	// DefaultEnvFile is the canonical config env file (typically
	// <configDir>/.env). It is used as a fallback when EnvFile is set to an
	// override path that has gone missing at container-launch time — e.g. a
	// mktemp path under /var/folders that macOS's tmp-reaper purges after a few
	// idle days, which otherwise kills long-idle scheduled tasks with an opaque
	// podman "--env-file ... no such file" exit 125. Empty disables the fallback.
	DefaultEnvFile     string
	Workspaces         []string // workspace directory paths
	WorktreesDir       string
	CodexAuthPath      string           // host path to codex auth cache directory (default: ~/.codex)
	HostClaudeBinary   string           // optional override for the `claude` binary path
	HostCodexBinary    string           // optional override for the `codex` binary path
	HostCursorBinary   string           // optional override for the `cursor-agent` binary path
	HostOpenCodeBinary string           // optional override for the `opencode` binary path
	HostPiBinary       string           // optional override for the `pi` binary path
	AgentNice          int              // niceness for agent processes (0 ⇒ default, negative disables)
	MaxAgents          int              // global concurrent agent-process budget (0 ⇒ unlimited)
	TmpDir             string           // base dir for ephemeral files bind-mounted into containers (must be Docker-accessible)
	Prompts            *prompts.Manager // prompt template manager; nil = use prompts.Default
	WorkspaceManager   *workspace.Manager
	Reg                *metrics.Registry // optional metrics registry; nil disables metric collection
	// AgentsDir is the filesystem directory scanned for user-authored
	// agent descriptors (*.yaml). Empty falls back to the default
	// (~/.wallfacer/agents/). Missing dir is not an error — the
	// runner uses the built-in catalog alone.
	AgentsDir string
	// FlowsDir is the filesystem directory scanned for user-authored
	// flow descriptors (*.yaml). Defaults to ~/.wallfacer/flows/
	// (overridable via WALLFACER_FLOWS_DIR). Same failure semantics
	// as AgentsDir.
	FlowsDir string
}

func defaultFlowsDir() string {
	if v := strings.TrimSpace(os.Getenv("WALLFACER_FLOWS_DIR")); v != "" {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".wallfacer", "flows")
}

// defaultAgentsDir returns the default location for user-authored
// agent YAML files. Respects WALLFACER_AGENTS_DIR when set; otherwise
// ~/.wallfacer/agents/. Returns an empty string if neither the env
// var nor the home directory are available (tests can supply an
// explicit RunnerConfig.AgentsDir to avoid this branch).
func defaultAgentsDir() string {
	if v := strings.TrimSpace(os.Getenv("WALLFACER_AGENTS_DIR")); v != "" {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".wallfacer", "agents")
}

// Runner orchestrates agent container execution for tasks.
// It manages worktree isolation, container lifecycle, and the commit pipeline.
type Runner struct {
	fixed            home // the only workspace of a runner without a workspace manager
	command          string
	envFile          string
	defaultEnvFile   string // fallback env file when envFile goes missing (see RunnerConfig.DefaultEnvFile)
	worktreesDir     string
	tmpDir           string
	workspaceManager *workspace.Manager
	codexAuthPath    string
	promptsMgr       *prompts.Manager                     // prompt template manager
	worktreeMu       sync.Mutex                           // serializes all worktree filesystem operations on worktreesDir
	repoMu           syncmap.Map[string, *sync.Mutex]     // per-repo mutex for serializing rebase+merge
	taskContainers   *containerRegistry                   // taskID → container name
	liveLogs         syncmap.Map[uuid.UUID, *livelog.Log] // live log buffers for in-progress turns
	oversightMu      syncmap.Map[string, *sync.Mutex]     // per-task mutex for serializing oversight generation
	containerCB      *circuitbreaker.Breaker              // circuit breaker for container launch operations
	backend          executor.Backend                     // pluggable sandbox backend (local podman/docker, host, future: k8s)
	backgroundWg     trackedwg.WaitGroup                  // tracks fire-and-forget background goroutines
	stopReasonMu     sync.RWMutex
	onStopReason     func(taskID uuid.UUID, stopReason string)
	agentSession     *agentsession.Runtime // agent session for chat; may be nil

	shutdownOnce   sync.Once // ensures Shutdown runs at most once
	shutdownCtx    context.Context
	shutdownCancel context.CancelFunc
	reg            *metrics.Registry // optional; nil disables metric collection

	// agents and flows are the built-in roles and flows merged with the user's
	// files in agentsDir and flowsDir. The folder watchers and the API reload
	// them while tasks and handlers read.
	agents     *catalog[agents.Registry]
	agentsDir  string
	flows      *catalog[flow.Registry]
	flowsDir   string
	flowEngine *flow.Engine

	// allowTestModel lets an in-process run with no model credential use the
	// runtime's deterministic test model instead of being refused. It keeps the
	// in-process paths testable without a credential or a network. Nothing in
	// RunnerConfig, the env file, or the process environment sets it: only
	// tests in this package assign it, so every other Runner refuses the run.
	allowTestModel bool
}

// ShutdownCtx returns the runner's shutdown context. It is cancelled when
// Shutdown() is called, allowing background goroutines and store operations
// to be cancelled on graceful shutdown.
func (r *Runner) ShutdownCtx() context.Context {
	return r.shutdownCtx
}

// ContainerCircuitAllow returns true when the container circuit breaker
// permits a new launch. Use this in handlers before promoting a task to
// in-progress to avoid firing launches that would immediately fail.
func (r *Runner) ContainerCircuitAllow() bool {
	return r.containerCB.Allow()
}

// ContainerCircuitOpen reports whether the container launch circuit breaker
// is currently open (runtime considered unavailable). It reads the breaker
// state WITHOUT side effects — unlike ContainerCircuitAllow, it never consumes
// the half-open probe or restarts the open window. Read-only callers such as
// the Prometheus gauge (scraped on a fixed interval) must use this; calling the
// mutating ContainerCircuitAllow on every scrape would steal the recovery probe
// from a real launch and make the gauge flap.
func (r *Runner) ContainerCircuitOpen() bool {
	return r.containerCB.State() != circuitbreaker.Closed
}

// RecordContainerFailure records a single container launch failure against
// the circuit breaker. Exposed primarily for testing.
func (r *Runner) RecordContainerFailure() {
	r.containerCB.RecordFailure()
}

// ContainerCircuitState returns the human-readable state of the container
// circuit breaker ("closed", "open", or "half-open").
func (r *Runner) ContainerCircuitState() string {
	return r.containerCB.State().String()
}

// ContainerCircuitFailures returns the current consecutive failure count of
// the container circuit breaker.
func (r *Runner) ContainerCircuitFailures() int {
	return r.containerCB.Failures()
}

// WaitBackground blocks until all fire-and-forget background goroutines
// (RunBackground, oversight generation, etc.) have completed. Intended for
// use in tests to avoid cleanup races with goroutines that write to
// temporary directories.
func (r *Runner) WaitBackground() {
	r.backgroundWg.Wait()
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

// SetAgentSession registers the agent session so that chat runs through
// the long-lived agent-session worker container instead of ephemeral containers.
func (r *Runner) SetAgentSession(p *agentsession.Runtime) {
	r.agentSession = p
}

// Shutdown waits for all tracked background goroutines to complete before
// returning. Call this after the HTTP server has stopped accepting new requests
// to ensure that oversight generation, title generation, and other
// fire-and-forget work finishes before the process exits.
// In-progress task containers are intentionally left running; they continue
// to completion independently and will be recovered on the next server start.
// must be called at most once.
func (r *Runner) Shutdown() {
	r.shutdownOnce.Do(func() {
		r.shutdownCancel()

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

// RunBackground starts the task's agent and returns at once.
func (r *Runner) RunBackground(taskID uuid.UUID, prompt, sessionID string, resumedFromWaiting bool) {
	r.taskBackground("run", taskID, func() { r.Run(taskID, prompt, sessionID, resumedFromWaiting) })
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

// SyncWorktreesBackground launches SyncWorktrees in a background goroutine
// tracked by backgroundWg so that WaitBackground can drain it before cleanup.
// The optional onDone callbacks are called after SyncWorktrees returns.
func (r *Runner) SyncWorktreesBackground(taskID uuid.UUID, sessionID string, prevStatus store.TaskStatus, onDone ...func()) {
	r.taskBackground("sync", taskID, func() {
		r.SyncWorktrees(taskID, sessionID, prevStatus)
		for _, fn := range onDone {
			fn()
		}
	})
}

// GenerateOversightBackground launches GenerateOversight in a background goroutine
// tracked by backgroundWg so that WaitBackground can drain it before cleanup.
func (r *Runner) GenerateOversightBackground(taskID uuid.UUID) {
	r.taskBackground("oversight", taskID, func() { r.GenerateOversight(taskID) })
}

// GenerateTitleBackground launches GenerateTitle in a background goroutine
// tracked by backgroundWg so that WaitBackground can drain it before cleanup.
func (r *Runner) GenerateTitleBackground(taskID uuid.UUID, prompt string) {
	r.taskBackground("title", taskID, func() { r.GenerateTitle(taskID, prompt) })
}

// NewRunner constructs a Runner from the given store and config. The returned
// Runner is ready for use: it has an initialized circuit breaker, sandbox
// backend. Call Shutdown() to drain background work.
func NewRunner(s *store.Store, cfg RunnerConfig) *Runner {
	mgr := cfg.Prompts
	if mgr == nil {
		mgr = prompts.Default
	}
	r := &Runner{
		fixed:            home{store: s, folders: cfg.Workspaces},
		command:          cfg.Command,
		envFile:          cfg.EnvFile,
		defaultEnvFile:   cfg.DefaultEnvFile,
		worktreesDir:     cfg.WorktreesDir,
		tmpDir:           cfg.TmpDir,
		codexAuthPath:    strings.TrimSpace(cfg.CodexAuthPath),
		promptsMgr:       mgr,
		workspaceManager: cfg.WorkspaceManager,
		taskContainers:   &containerRegistry{},
	}
	agentsDir := cfg.AgentsDir
	if agentsDir == "" {
		agentsDir = defaultAgentsDir()
	}
	var err error
	r.agents, err = newCatalog(func() (*agents.Registry, error) { return agents.NewMergedRegistry(agentsDir) }, agents.NewBuiltinRegistry())
	if err != nil {
		logger.Runner.Warn("agents: user dir load failed, using built-in registry", "dir", agentsDir, "error", err)
	}
	r.agentsDir = agentsDir
	flowsDir := cfg.FlowsDir
	if flowsDir == "" {
		flowsDir = defaultFlowsDir()
	}
	r.flows, err = newCatalog(func() (*flow.Registry, error) { return flow.NewMergedRegistry(flowsDir) }, flow.NewBuiltinRegistry())
	if err != nil {
		logger.Runner.Warn("flows: user dir load failed, using built-in registry", "dir", flowsDir, "error", err)
	}
	r.flowsDir = flowsDir
	r.flowEngine = flow.NewEngine(r)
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

	// Initialize container circuit breaker.
	// Defaults: 5 consecutive failures trip the breaker; it stays open for
	// 30 s before allowing a single probe (half-open).
	// Both values can be overridden via environment variables.
	cbThreshold := envutil.IntMin("WALLFACER_CONTAINER_CB_THRESHOLD", constants.DefaultCBThreshold, 1)
	cbOpenSec := envutil.IntMin("WALLFACER_CONTAINER_CB_OPEN_SECONDS", 30, 1)
	r.containerCB = circuitbreaker.New(cbThreshold, time.Duration(cbOpenSec)*time.Second)
	// Best-effort construction: an unresolved agent binary yields a backend
	// whose Launch returns a clear error, rather than crashing the process.
	// The run command fails fast separately via executor.RequireClaude, so the
	// constructor stays usable for tests and env-config probing.
	hb, _ := executor.NewHostBackend(executor.HostBackendConfig{
		ClaudeBinary:   cfg.HostClaudeBinary,
		CodexBinary:    cfg.HostCodexBinary,
		CursorBinary:   cfg.HostCursorBinary,
		OpenCodeBinary: cfg.HostOpenCodeBinary,
		PiBinary:       cfg.HostPiBinary,
		AgentNice:      cfg.AgentNice,
		MaxAgents:      cfg.MaxAgents,
	})
	r.backend = hb
	r.reg = cfg.Reg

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

// WorkspaceManager returns the runner's workspace manager.
func (r *Runner) WorkspaceManager() *workspace.Manager {
	return r.workspaceManager
}

// Command returns the container runtime binary path (podman/docker).
func (r *Runner) Command() string {
	return r.command
}

// EnvFile returns the path to the env file used for containers.
func (r *Runner) EnvFile() string {
	return r.envFile
}

// WorktreesDir returns the directory where task worktrees are created.
func (r *Runner) WorktreesDir() string {
	return r.worktreesDir
}

// TmpDir returns the base directory for ephemeral files bind-mounted into containers.
func (r *Runner) TmpDir() string {
	return r.tmpDir
}

// Prompts returns the prompt template Manager used by this runner.
func (r *Runner) Prompts() *prompts.Manager {
	return r.promptsMgr
}

// SandboxBackend returns the sandbox backend used for container operations.
func (r *Runner) SandboxBackend() executor.Backend {
	return r.backend
}

// CodexAuthPath returns the validated host path used for codex auth cache
// mounts, or an empty string when unavailable.
func (r *Runner) CodexAuthPath() string {
	return r.hostCodexAuthPath()
}

// HostCodexAuthStatus validates the host codex auth cache and returns whether
// it appears usable for sandbox auth, plus a reason when unusable.
func (r *Runner) HostCodexAuthStatus(now time.Time) (bool, string) {
	path := r.hostCodexAuthPath()
	if path == "" {
		return false, "host codex auth cache not found"
	}
	raw, err := os.ReadFile(filepath.Join(path, "auth.json"))
	if err != nil {
		return false, "failed to read host codex auth cache"
	}
	var parsed struct {
		AuthMode string `json:"auth_mode"`
		Tokens   struct {
			AccessToken  string `json:"access_token"`
			RefreshToken string `json:"refresh_token"`
		} `json:"tokens"`
	}
	if err := json.Unmarshal(raw, &parsed, jsonopt.Read); err != nil {
		return false, "host codex auth cache is malformed"
	}
	access := strings.TrimSpace(parsed.Tokens.AccessToken)
	refresh := strings.TrimSpace(parsed.Tokens.RefreshToken)
	if access == "" && refresh == "" {
		return false, "host codex auth cache has no tokens"
	}
	if access != "" && isJWTExpired(access, now) && refresh == "" {
		return false, "host codex access token is expired and no refresh token is present"
	}
	return true, ""
}

// hostCodexAuthPath validates and returns the host Codex auth cache directory
// path, or "" if the path is empty, doesn't exist, or lacks an auth.json file.
func (r *Runner) hostCodexAuthPath() string {
	path := strings.TrimSpace(r.codexAuthPath)
	if path == "" {
		return ""
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return ""
	}
	authFile := filepath.Join(path, "auth.json")
	if stat, err := os.Stat(authFile); err == nil && !stat.IsDir() {
		return path
	}
	return ""
}

// isJWTExpired checks whether a JWT's "exp" claim is at or past now.
// Returns false for malformed tokens (non-3-segment, invalid base64, missing exp).
func isJWTExpired(raw string, now time.Time) bool {
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if err := jwt.DecodePayload(raw, &claims); err != nil || claims.Exp <= 0 {
		return false
	}
	return now.Unix() >= claims.Exp
}

// repoLock returns a per-repo mutex, creating one on first access.
// Used to serialize rebase+merge operations on the same repository.
func (r *Runner) repoLock(repoPath string) *sync.Mutex {
	mu, _ := r.repoMu.LoadOrStore(repoPath, &sync.Mutex{})
	return mu
}

// oversightLock returns the per-task mutex for serializing oversight generation.
// The mutex is created on first access and stored in oversightMu.
func (r *Runner) oversightLock(taskID uuid.UUID) *sync.Mutex {
	mu, _ := r.oversightMu.LoadOrStore(taskID.String(), &sync.Mutex{})
	return mu
}

// KillContainer sends a kill signal to the running container for a task.
// Kill goes through the SandboxHandle when registered; otherwise it is a no-op
// (container already exited or was never launched).
// Safe to call when no container is running — errors are silently ignored.
func (r *Runner) KillContainer(taskID uuid.UUID) {
	if h := r.taskContainers.GetHandle(taskID); h != nil {
		_ = h.Kill()
	}
}

// WorkerStats returns zero values. Retained on the interface for downstream
// callers; the host backend does not manage worker containers.
func (r *Runner) WorkerStats() executor.WorkerStatsInfo {
	return executor.WorkerStatsInfo{}
}

// StopTaskWorker is a no-op under the host backend.
func (r *Runner) StopTaskWorker(_ uuid.UUID) {}
