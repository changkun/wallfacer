// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/metrics"
	"latere.ai/x/pkg/otel"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/handler"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
)

// initServer starts everything behind `wallfacer run` and returns it with the
// listener bound and nothing served yet. The caller serves and shuts down.
func initServer(configDir string, cfg ServerConfig, vueDist, docsFS fs.FS) *ServerComponents {
	telemetryShutdown := startTelemetry(cfg.LogFormat)
	initConfigDir(configDir, cfg.EnvFile)
	migrateConfigDir(configDir, cfg.DataDir)

	wsMgr := openWorkspaces(configDir, cfg)
	settings := readSettings(cfg.EnvFile)
	reg := metrics.NewRegistry()
	r := newRunner(configDir, cfg.EnvFile, settings.Config, wsMgr, reg)

	ctx, stop := signal.NotifyContext(context.Background(), shutdownSignals...)
	prepareStores(ctx, wsMgr, r)
	go r.StartWorktreeGC(ctx)
	go r.StartWorktreeHealthWatcher(ctx)

	h := handler.NewHandler(wsMgr.Snapshot().Store, r, configDir, nil, reg)
	if !settings.cloudMode && settings.ServerAPIKey == "" {
		settings.ServerAPIKey = generatedServerAPIKey(configDir)
	}
	signIn := newAccount(settings, cfg.Addr, configDir)
	h.SetAuth(signIn.client)
	h.SetCloudMode(settings.cloudMode)
	connectGitHub(h, configDir, signIn)
	startCoordination(ctx, h, configDir, wsMgr, signIn)
	if !settings.cloudMode {
		offerDeviceSignIn(h, signIn)
	}

	session := newAgentSession(configDir, cfg.EnvFile, wsMgr, r)
	h.SetAgentSession(session)
	r.SetAgentSession(session)
	startAutomation(ctx, h, r)
	registerMetrics(reg, wsMgr, r)

	ln, port := listen(ctx, cfg.Addr)
	switchOffStrayRedirect(h, signIn, cfg.Addr, port)

	mux := BuildMux(h, reg, IndexViewData{ServerAPIKey: settings.ServerAPIKey}, docsFS, vueDist, settings.cloudMode)
	return &ServerComponents{
		Srv: &http.Server{
			Handler:     withMiddleware(mux, h, reg, settings, signIn, normalizeBrowserVisibleHostPort(cfg.Addr, ln.Addr())),
			BaseContext: func(net.Listener) context.Context { return ctx },
		},
		Ln:                ln,
		Runner:            r,
		AgentSession:      session,
		Ctx:               ctx,
		Stop:              stop,
		ActualPort:        port,
		TelemetryShutdown: telemetryShutdown,
	}
}

// serverSettings is what the env file and the environment configure. A variable
// of the environment wins over the same one in the file, so that it can be
// overridden for one run without editing the file.
type serverSettings struct {
	envconfig.Config
	file      map[string]string
	cloudMode bool
}

func (s serverSettings) lookup(key string) string { return envconfig.Lookup(s.file, key) }

func readSettings(envFile string) serverSettings {
	var s serverSettings
	if parsed, err := envconfig.Parse(envFile); err == nil {
		s.Config = parsed
	}
	file, err := envconfig.ReadRaw(envFile)
	if errors.Is(err, envconfig.ErrSecretStore) {
		logger.Fatal("read provider credentials", "error", err)
	}
	s.file = file
	s.cloudMode = envconfig.ParseBoolFlag(s.lookup("WALLFACER_CLOUD"))
	return s
}

// startTelemetry sets up the process's tracing and log export and returns what
// flushes them. It runs before anything logs, and before the HTTP clients of
// the other packages are used, which take the tracer it registers. The terminal
// shows the same records as before.
func startTelemetry(logFormat string) func(context.Context) error {
	base, shutdown, err := otel.Bootstrap(context.Background(), otel.Config{
		ServiceName: "wallfacer",
		Version:     Version,
		Stdout:      logger.NewFormatHandler(logFormat),
	})
	logger.Adopt(base)
	if err != nil {
		logger.Main.Warn("otlp logs init failed; continuing on stdout", "error", err)
	}
	return shutdown
}

// migrateConfigDir brings the files of earlier versions to their present form.
// It does nothing when there are none, and runs before anything reads them.
func migrateConfigDir(configDir, dataDir string) {
	if moved, err := store.MigrateAgentSessionsDir(configDir); err != nil {
		logger.Main.Warn("agent-sessions dir migration failed", "error", err)
	} else if moved {
		logger.Main.Info("migrated legacy planning/ dir to agent-sessions/")
	}
	stamp := time.Now().UTC().Format("20060102-150405")
	if migrated, err := workspace.MigrateToWorkspaces(configDir, dataDir, stamp); err != nil {
		logger.Main.Warn("workspace migration failed", "error", err)
	} else if migrated {
		logger.Main.Info("migrated workspace groups to workspaces.json")
	}
}

// openWorkspaces opens the workspace that was open last, if any.
func openWorkspaces(configDir string, cfg ServerConfig) *workspace.Manager {
	wsMgr, err := workspace.NewManager(configDir, cfg.DataDir, cfg.EnvFile, nil)
	if err != nil {
		logger.Fatal("workspace manager", "error", err)
	}
	return wsMgr
}

func newRunner(configDir, envFile string, env envconfig.Config, wsMgr *workspace.Manager, reg *metrics.Registry) *runner.Runner {
	codexAuthPath := ""
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		codexAuthPath = filepath.Join(home, ".codex")
	}
	r := runner.NewRunner(wsMgr.Snapshot().Store, runner.RunnerConfig{
		EnvFile:            envFile,
		DefaultEnvFile:     filepath.Join(configDir, ".env"),
		WorktreesDir:       makeDir(configDir, "worktrees"),
		TmpDir:             makeDir(configDir, "tmp"),
		CodexAuthPath:      codexAuthPath,
		HostClaudeBinary:   env.HostClaudeBinary,
		HostCodexBinary:    env.HostCodexBinary,
		HostCursorBinary:   env.HostCursorBinary,
		HostOpenCodeBinary: env.HostOpenCodeBinary,
		HostPiBinary:       env.HostPiBinary,
		AgentNice:          env.AgentNice,
		MaxAgents:          env.MaxAgents,
		Prompts:            prompts.NewManager(filepath.Join(configDir, "prompts")),
		WorkspaceManager:   wsMgr,
		Reg:                reg,
	})
	r.PruneUnknownWorktrees()
	return r
}

// makeDir returns the directory called name in configDir, which it creates.
func makeDir(configDir, name string) string {
	dir := filepath.Join(configDir, name)
	if err := os.MkdirAll(dir, 0755); err != nil {
		logger.Fatal("create "+name+" dir", "error", err)
	}
	return dir
}

// prepareStores has every workspace treated the same when its tasks are opened,
// whether at the start or hours later: finished tasks reach their specs, tasks
// deleted long ago are purged, and tasks an earlier run left behind go on.
func prepareStores(ctx context.Context, wsMgr *workspace.Manager, r *runner.Runner) {
	driftTester := handler.NewRunnerDriftTester(r)
	retentionDays := tombstoneRetentionDays()
	wsMgr.OnStoreOpen(func(snap workspace.Snapshot) {
		logger.Main.Info("store loaded", "path", snap.ScopedDataDir)
		folders := func() []string { return wsMgr.FoldersForKey(snap.Key) }
		//nolint:contextcheck // the hook runs when a task finishes and has no caller's context
		snap.Store.OnDone = handler.SpecCompletionHook(folders, driftTester, nil)
		snap.Store.PurgeExpiredTombstones(retentionDays)
		runner.RecoverOrphanedTasks(ctx, snap.Store, r)
	})
}

// tombstoneRetentionDays is how long a deleted task can still be restored.
func tombstoneRetentionDays() int {
	if v, err := strconv.Atoi(os.Getenv("WALLFACER_TOMBSTONE_RETENTION_DAYS")); err == nil && v > 0 {
		return v
	}
	return constants.DefaultTombstoneRetentionDays
}

func newAgentSession(configDir, envFile string, wsMgr *workspace.Manager, r *runner.Runner) *agentsession.Runtime {
	open := wsMgr.Snapshot()
	return agentsession.New(agentsession.Config{
		Backend:     r.SandboxBackend(),
		Workspaces:  open.Workspaces,
		EnvFile:     envFile,
		Fingerprint: open.Key,
		ConfigDir:   configDir,
	})
}

// startAutomation starts the watchers that act on tasks without being asked,
// until ctx ends.
func startAutomation(ctx context.Context, h *handler.Handler, r *runner.Runner) {
	// A task that used up its context will not get further on its own, so
	// starting the next ones would spend the budget without progress.
	r.SetStopReasonHandler(func(_ uuid.UUID, stopReason string) {
		if stopReason == "max_tokens" {
			h.SetAutoimplement(false)
		}
	})
	h.StartAutoPromoter(ctx)
	h.StartAutoRetrier(ctx)
	h.StartRoutineEngine(ctx)
	h.StartWaitingSyncWatcher(ctx)
	h.StartAutoTester(ctx)
	h.StartAutoSubmitter(ctx)
	h.StartAutoReview(ctx)
}
