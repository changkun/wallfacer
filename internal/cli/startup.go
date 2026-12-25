// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"context"
	"fmt"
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
// listener bound and nothing served yet. The caller serves and shuts down. When
// it fails, the workers it has started are stopped.
func initServer(configDir string, cfg ServerConfig, vueDist, docsFS fs.FS) (_ *ServerComponents, err error) {
	telemetryShutdown := startTelemetry(cfg.LogFormat)
	if err := initConfigDir(configDir, cfg.EnvFile); err != nil {
		return nil, err
	}
	migrateConfigDir(configDir, cfg.DataDir)

	// Without a list of folders it opens the workspace that was open last.
	wsMgr, err := workspace.NewManager(configDir, cfg.DataDir, cfg.EnvFile, nil)
	if err != nil {
		return nil, fmt.Errorf("workspace manager: %w", err)
	}
	settings, err := readSettings(configDir, cfg.EnvFile)
	if err != nil {
		return nil, err
	}
	signIn, err := newAccount(settings, cfg.Addr, configDir)
	if err != nil {
		return nil, err
	}
	reg := metrics.NewRegistry()
	r, err := newRunner(configDir, cfg.EnvFile, settings.Config, wsMgr, reg)
	if err != nil {
		return nil, err
	}

	ctx, stop := signal.NotifyContext(context.Background(), shutdownSignals...)
	defer func() {
		if err != nil {
			stop()
			r.Shutdown()
		}
	}()
	prepareStores(ctx, wsMgr, r)
	go r.StartWorktreeGC(ctx)
	go r.StartWorktreeHealthWatcher(ctx)

	h := handler.NewHandler(wsMgr.Snapshot().Store, r, configDir, nil, reg)
	defer func() {
		if err != nil {
			h.Close()
		}
	}()
	h.SetVersion(versionName())
	h.SetTombstoneRetention(tombstoneRetentionDays())
	h.SetAuth(signIn.client)
	h.SetCloudMode(settings.cloudMode)
	connectGitHub(h, configDir, signIn)
	// One connection carries the comments of one person, so a server for several
	// people has none.
	if !settings.cloudMode {
		startCoordination(ctx, h, configDir, wsMgr, signIn, settings)
		offerDeviceSignIn(h, signIn)
	}

	session := newAgentSession(configDir, cfg.EnvFile, wsMgr, r)
	h.Board().SetAgentSession(session)
	startAutomation(ctx, h.Board(), r)
	registerMetrics(reg, wsMgr, r)

	ln, port, err := listen(ctx, cfg.Addr)
	if err != nil {
		return nil, err
	}
	switchOffStrayRedirect(h, signIn, cfg.Addr, port)

	mux := BuildMux(h, reg, IndexViewData{ServerAPIKey: settings.ServerAPIKey}, docsFS, vueDist, settings.cloudMode)
	return &ServerComponents{
		Srv: &http.Server{
			Handler:     withMiddleware(mux, h, reg, settings, signIn, normalizeBrowserVisibleHostPort(cfg.Addr, ln.Addr())),
			BaseContext: func(net.Listener) context.Context { return ctx },
		},
		Ln:                ln,
		Handler:           h,
		Runner:            r,
		AgentSession:      session,
		Ctx:               ctx,
		Stop:              stop,
		ActualPort:        port,
		TelemetryShutdown: telemetryShutdown,
	}, nil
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

// readSettings reads the env file and gives a local instance without a server
// key the one generated for it. A file that cannot be read is an error, since a
// server that goes on without it may be missing its key or its cloud mode.
func readSettings(configDir, envFile string) (serverSettings, error) {
	parsed, err := envconfig.Parse(envFile)
	if err != nil {
		return serverSettings{}, fmt.Errorf("read the settings: %w", err)
	}
	file, err := envconfig.ReadRaw(envFile)
	if err != nil {
		return serverSettings{}, fmt.Errorf("read the settings: %w", err)
	}
	s := serverSettings{Config: parsed, file: file}
	s.cloudMode = envconfig.ParseBoolFlag(s.lookup("WALLFACER_CLOUD"))
	if !s.cloudMode && s.ServerAPIKey == "" {
		if s.ServerAPIKey, err = generatedServerAPIKey(configDir); err != nil {
			return serverSettings{}, err
		}
	}
	return s, nil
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

func newRunner(configDir, envFile string, env envconfig.Config, wsMgr *workspace.Manager, reg *metrics.Registry) (*runner.Runner, error) {
	worktreesDir, tmpDir := filepath.Join(configDir, "worktrees"), filepath.Join(configDir, "tmp")
	for _, dir := range []string{worktreesDir, tmpDir} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return nil, fmt.Errorf("create the working directories: %w", err)
		}
	}
	codexAuthPath := ""
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		codexAuthPath = filepath.Join(home, ".codex")
	}
	r := runner.NewRunner(wsMgr.Snapshot().Store, runner.RunnerConfig{
		EnvFile:            envFile,
		DefaultEnvFile:     filepath.Join(configDir, ".env"),
		WorktreesDir:       worktreesDir,
		TmpDir:             tmpDir,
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
	return r, nil
}

// prepareStores has every workspace treated the same when its tasks are opened,
// whether at the start or hours later: finished tasks reach their specs, tasks
// deleted long ago are purged, and tasks an earlier run left behind go on.
func prepareStores(ctx context.Context, wsMgr *workspace.Manager, r *runner.Runner) {
	driftTester := handler.NewDriftTester(r)
	retentionDays := tombstoneRetentionDays()
	wsMgr.OnStoreOpen(func(snap workspace.Snapshot) {
		logger.Main.Info("store loaded", "path", snap.ScopedDataDir)
		folders := func() []string { return wsMgr.FoldersForKey(snap.Key) }
		//nolint:contextcheck // the hook runs when a task finishes and has no caller's context
		snap.Store.OnDone = handler.SpecCompletionHook(folders, driftTester)
		snap.Store.PurgeExpiredTombstones(retentionDays)
		r.RecoverOrphanedTasks(ctx, snap.Store)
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
func startAutomation(ctx context.Context, b *handler.Board, r *runner.Runner) {
	// A task that used up its context will not get further on its own, so
	// starting the next ones would spend the budget without progress.
	r.SetStopReasonHandler(func(_ uuid.UUID, stopReason string) {
		if stopReason == "max_tokens" {
			b.SetAutoimplement(false)
		}
	})
	b.StartAutoPromoter(ctx)
	b.StartAutoRetrier(ctx)
	b.StartRoutineEngine(ctx)
	b.StartWaitingSyncWatcher(ctx)
	b.StartAutoTester(ctx)
	b.StartAutoSubmitter(ctx)
	b.StartAutoReview(ctx)
}
