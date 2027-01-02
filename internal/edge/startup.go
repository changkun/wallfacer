// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/metrics"
	"latere.ai/x/pkg/otel"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/atlatere"
	"latere.ai/x/wallfacer/internal/atlatere/connection"
	"latere.ai/x/wallfacer/internal/backup"
	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/calendar/google"
	"latere.ai/x/wallfacer/internal/calendar/mac"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/device"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/flow"
	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/hookfile"
	"latere.ai/x/wallfacer/internal/linear"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/pkg/folderlock"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/running"
	"latere.ai/x/wallfacer/internal/scratch"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/slack"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/speech"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
)

// Start starts everything that Wallfacer does on this computer and returns it with the
// listener bound and nothing served yet. The caller serves and shuts down. When
// it fails, the workers it has started are stopped. It fails with
// [running.Elsewhere] when a server has the same tasks already. Without vueDist it
// serves the API alone, for a caller that has windows of its own.
func Start(configDir string, cfg ServerConfig, vueDist, docsFS fs.FS) (_ *ServerComponents, err error) {
	surviveClosedOutput() // first, because a conversion must not break off at a line of the log
	telemetryShutdown := startTelemetry(cfg)
	if err := initConfigDir(configDir, cfg.EnvFile); err != nil {
		return nil, err
	}
	tasks, err := running.Take(cfg.DataDir)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			tasks.Close()
		}
	}()
	if err := Convert(context.Background(), backup.Place{Config: configDir, Data: cfg.DataDir, EnvFile: cfg.EnvFile}, cfg.Addr); err != nil {
		return nil, err
	}
	folder, err := useFolder(configDir)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			folder.Close()
		}
	}()

	EndLeftAgents(configDir) // before anything goes on in their working copies, or takes their files away
	temporary, err := makeScratch(configDir)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			temporary.Remove()
		}
	}()
	settings, err := readSettings(configDir, cfg.EnvFile)
	if err != nil {
		return nil, err
	}
	code := computer.With(programsOfAgents(configDir, temporary.Path(), cfg.EnvFile, settings.Config), worktreesIn(configDir), temporary.Path())
	wsMgr := workspace.NewManager(workspace.Config{Code: code, ConfigDir: configDir, DataDir: cfg.DataDir, OpenStore: store.NewFileStore})
	reg := metrics.NewRegistry()
	connection := newGitHub(cfg.EnvFile)
	signIn := newAccount(context.Background(), settings, cfg.Addr, configDir)
	joined := openOrganizations(configDir, cfg.EnvFile, signIn.keeper, code)
	hookFiles, err := hookfile.Open(configDir)
	if err != nil { // the person is asked again
		logger.Main.Warn("which hooks of repositories are allowed is not known", "error", err)
	}
	atLatere := newConnection(configDir, cfg.EnvFile)
	r, err := newRunner(configDir, temporary.Path(), cfg.EnvFile, settings.Config, wsMgr, connection, atLatere, joined.rules, hookFiles, reg)
	if err != nil {
		return nil, err
	}
	if settings.ConnectLatere {
		atLatere.Keep() // before the tasks go on, which may be with the agent there
	}

	ctx, stop := signal.NotifyContext(context.Background(), shutdownSignals()...)
	loops := new(sync.WaitGroup)
	loop := func(run func(context.Context)) { loops.Go(func() { run(ctx) }) }
	defer func() {
		if err != nil {
			stop()
			r.Shutdown()
			atLatere.Stop()
			loops.Wait()
		}
	}()
	prepareStores(ctx, wsMgr, r)
	loop(r.KeepLine)
	loop(r.KeepHooks)
	loop(r.StartWorktreeGC)
	loop(r.StartPuttingFilesAway)
	loop(r.StartWorktreeHealthWatcher)
	loop(r.DescribeTasks)

	app := core.New(wsMgr, r, configDir, reg)
	defer func() {
		if err != nil {
			app.Close()
		}
	}()
	app.SetTombstoneRetention(tombstoneRetentionDays())
	app.SetGitHub(connection)
	app.SetLinear(linear.NewConnection(linear.API, envconfig.Secret{EnvFile: cfg.EnvFile, Name: linearSecret}))
	app.SetRules(joined.rules)
	app.SetHookFiles(hookFiles)
	r.SetTaskMaker(app.MakeTaskAfter)
	app.SetTeams(joined)
	choice := speech.New(filepath.Join(configDir, "recording.json"), envconfig.Secret{EnvFile: cfg.EnvFile, Name: speechSecret}, filepath.Join(temporary.Path(), "speech"))
	app.SetSpeech(choice)
	calendarDir := filepath.Join(configDir, "calendars")
	connected := newConnectedCalendars(calendarDir, func(name string) calendar.Keeper {
		return envconfig.Secret{EnvFile: cfg.EnvFile, Name: name}
	}, google.Public, mac.Here())
	book := calendar.NewBook(calendarDir, connected.accounts)
	wsMgr.OnDelete(func(id string, _ *store.Store) {
		if err := book.ForgetWorkspace(id); err != nil {
			logger.Main.Warn("what was planned for a deleted workspace is still there", "workspace", id, "error", err)
		}
	})
	e := New(app, book)
	e.api.SetVersion(cmp.Or(cfg.Version, "dev"))
	told := notice.NewRecord(filepath.Join(configDir, "notices.json"))
	e.agenda.crier.Keep(told)
	wsMgr.OnDelete(func(id string, _ *store.Store) {
		if err := told.Forget(id); err != nil {
			logger.Main.Warn("what the person was told about a deleted workspace is still there", "workspace", id, "error", err)
		}
	})
	app.SetCrier(e.agenda.crier.Say)
	away := e.tellAway(slack.NewConnection(slack.Services, envconfig.Secret{EnvFile: cfg.EnvFile, Name: slackSecret}))
	if cfg.Awake != nil {
		e.awake = cfg.Awake
	}
	if cfg.Newer != nil {
		e.looker = cfg.Newer
	}
	e.startedIn = repositoryAt(cfg.StartedIn)
	e.account.keeper, e.account.ctx, e.account.learn = signIn.keeper, ctx, joined.latere.learn
	e.calendars = connected
	e.speech = speechRoutes{choice}
	e.backups = backupRoutes{backup.NewKeeper(
		backup.Place{Config: configDir, Data: cfg.DataDir, EnvFile: cfg.EnvFile}, cmp.Or(cfg.Version, "dev"), e.agenda.tellNoBackup,
	), cfg.Commands}
	e.organizations = joined
	e.latere = latereRoutes{atLatere, cfg.EnvFile}
	joined.on.load(filepath.Join(configDir, "coordination-opt-in"), settings.lookup("WALLFACER_COORDINATION"))
	joined.start(ctx, &links{
		ctx: ctx, loop: loops.Go, app: app, workspaces: wsMgr, rules: joined.rules, on: &joined.on, configDir: configDir, version: cmp.Or(cfg.Version, "dev"),
		configured: settings.lookup("WALLFACER_COORDINATION_URL"), latere: newCommenter(signIn),
	})

	// A task that used up its context will not get further on its own, so
	// starting the next ones would spend the budget without progress.
	r.SetStopReasonHandler(func(task uuid.UUID, stopReason string) {
		if stopReason == "max_tokens" {
			app.StopImplementing(ctx, task)
		}
	})
	app.StartAutomation(ctx)
	loop(e.agenda.follow)
	loop(e.agenda.mornings)
	loop(connected.accounts.Run)
	loop(app.DeleteDueSound)
	registerMetrics(reg, wsMgr, r)

	ln, port, err := listen(ctx, cfg.Addr)
	if err != nil {
		return nil, err
	}
	// An app that talks to this server prints its address, and is not at it.
	r.Previews().Avoid(port)
	e.account.strayRedirect = strayRedirect(signIn, cfg.Addr, port)

	e.devices = deviceRoutes{known: device.Open(filepath.Join(configDir, "devices.json")), at: ln.Addr(), commands: cfg.Commands}
	mux := e.Routes(reg, IndexViewData{ServerAPIKey: settings.ServerAPIKey, Version: cfg.Version}, docsFS, vueDist)
	loop(e.backups.keeper.Run)
	loop(away.Run) // a message can lead to where the server listens
	// Last, because from here on somebody shuts the server down, which lets go of it.
	if settings.KeepAwake {
		if err := e.awake.Keep(true); err != nil {
			logger.Main.Info("the computer may go to sleep while agents work", "reason", err)
		}
	}
	e.looker.Look(settings.LookForUpdates)
	address := browserURL(cfg.Addr, port)
	tasks.AnswersAt(address)
	return &ServerComponents{
		Srv: &http.Server{
			Handler:     withMiddleware(mux, reg, settings, signIn, e.devices, normalizeBrowserVisibleHostPort(cfg.Addr, ln.Addr())),
			BaseContext: func(net.Listener) context.Context { return ctx },
			// Everybody in the network can connect, and a connection takes one of the files
			// that this process may have open.
			ReadHeaderTimeout: 10 * time.Second,
			IdleTimeout:       2 * time.Minute,
		},
		Ln:                ln,
		App:               app,
		Runner:            r,
		Ctx:               ctx,
		Stop:              stop,
		ActualPort:        port,
		URL:               address,
		TelemetryShutdown: telemetryShutdown,
		awake:             e.awake,
		looker:            e.looker,
		atLatere:          atLatere,
		folder:            folder,
		tasks:             tasks,
		temporary:         temporary,
		loops:             loops,
	}, nil
}

// useFolder keeps what is in the folder from being replaced by a restore for as long as
// the server runs. A disk that has no locks is no reason not to start.
func useFolder(configDir string) (*folderlock.Lock, error) {
	lock, err := folderlock.Use(configDir)
	if errors.Is(err, folderlock.ErrInUse) {
		return nil, fmt.Errorf("a backup is being restored into %s; start again when that is done", configDir)
	}
	if err != nil {
		logger.Main.Warn("a restore would not notice that this server runs", "error", err)
	}
	return lock, nil
}

// serverSettings is what the env file and the environment configure. A variable
// of the environment wins over the same one in the file, so that it can be
// overridden for one run without editing the file.
type serverSettings struct {
	envconfig.Config
	file map[string]string
}

func (s serverSettings) lookup(key string) string { return envconfig.Lookup(s.file, key) }

// errForSeveralPeople refuses the start of a server that was set up for several
// people. Without the switch that this version no longer has, it would be a
// server for one person, which hands its key to everybody who comes through a
// proxy on the same machine.
var errForSeveralPeople = errors.New("WALLFACER_CLOUD is set, but `wallfacer run` is for the one person who uses this computer; remove the variable to start it that way")

// readSettings reads the env file and gives an instance without a server key
// the one generated for it. A file that cannot be read is an error, since a
// server that goes on without it may be missing its key.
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
	if envconfig.ParseBoolFlag(s.lookup("WALLFACER_CLOUD")) {
		return serverSettings{}, errForSeveralPeople
	}
	if strings.TrimSpace(s.ServerAPIKey) == "" {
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
func startTelemetry(cfg ServerConfig) func(context.Context) error {
	base, shutdown, err := otel.Bootstrap(context.Background(), otel.Config{
		ServiceName: "wallfacer",
		Version:     cfg.Version,
		Stdout:      logger.NewFormatHandler(cfg.LogFormat, cfg.LogLevel),
	})
	logger.Adopt(base)
	if err != nil {
		logger.Main.Warn("otlp logs init failed; continuing on stdout", "error", err)
	}
	return shutdown
}

// EndLeftAgents ends the agents of a server that has died, by what is written about them in its
// folder.
func EndLeftAgents(configDir string) { executor.EndLeftovers(agentsIn(configDir)) }

// agentsIn is the folder that says which agents run.
func agentsIn(configDir string) string { return filepath.Join(configDir, "processes") }

// makeScratch makes the folder for what this server needs only while it runs. It waits for another
// one that starts with the same settings and removes what was left.
func makeScratch(configDir string) (*scratch.Folder, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	return scratch.Make(ctx, filepath.Join(configDir, "tmp"), gitbranch.ForgetCopies)
}

// worktreesIn is the folder with the working copies of all tasks.
func worktreesIn(configDir string) string { return filepath.Join(configDir, "worktrees") }

// Hosted says whether the agent at latere.ai can work on the tasks of a server with this folder and
// this env file. One that is to connect this computer does so when it starts.
func Hosted(configDir, envFile string) harness.Hosted {
	lookup := envconfig.Variables(envFile)
	found := atlatere.Check(context.Background(), lookup, worktreesIn(configDir))
	if p, is := errors.AsType[*atlatere.Problem](found); is && p.Kind == atlatere.NotServed && atlatere.IsKept(lookup) {
		return harness.Hosted{Ready: true}
	}
	return atlatere.Agent(found)
}

// newConnection returns what keeps this computer connected to latere.ai for the tasks of the server.
func newConnection(configDir, envFile string) *connection.Keeper {
	return connection.New(connection.Place{
		Lookup: func(name string) string { return envconfig.Variables(envFile)(name) }, // as they are now
		Folder: worktreesIn(configDir),
		Remember: func(name string, pid int) (func() error, error) {
			record, err := executor.Remember(agentsIn(configDir), name, pid)
			return record.End, err
		},
	})
}

// programsOfAgents returns what starts the agents, for tasks and chats alike.
func programsOfAgents(configDir, tmpDir, envFile string, env envconfig.Config) executor.Backend {
	return executor.NewHostBackend(executor.HostBackendConfig{
		Binaries:       env.Binaries,
		EnvFile:        envFile,
		DefaultEnvFile: filepath.Join(configDir, ".env"),
		AgentNice:      env.AgentNice,
		MaxAgents:      env.MaxAgents,
		Running:        agentsIn(configDir),
		Sessions:       filepath.Join(configDir, backup.SessionsName),
		Temporary:      tmpDir,
	})
}

func newRunner(configDir, tmpDir, envFile string, env envconfig.Config, wsMgr *workspace.Manager, connection *github.Connection, atLatere *connection.Keeper, book *rules.Book, hookFiles *hookfile.Book, reg *metrics.Registry) (*runner.Runner, error) {
	worktreesDir := worktreesIn(configDir)
	if err := os.MkdirAll(worktreesDir, 0o755); err != nil {
		return nil, fmt.Errorf("create the folder of the working copies: %w", err)
	}
	r := runner.NewRunner(nil, runner.RunnerConfig{
		Code:             wsMgr.Code,
		EnvFile:          envFile,
		WorktreesDir:     worktreesDir,
		TmpDir:           tmpDir,
		AgentsDir:        agents.Dir(configDir),
		FlowsDir:         flow.Dir(configDir),
		Binaries:         env.Binaries,
		MaxAgents:        env.MaxAgents,
		Silence:          constants.AgentSilence,
		Prompts:          prompts.NewManager(filepath.Join(configDir, "prompts")),
		WorkspaceManager: wsMgr,
		Host:             shipping.GitHub{Connection: connection, Code: wsMgr.Code},
		Rules:            book,
		Hosted:           func() harness.Hosted { return atLatere.Agent(context.Background()) },
		HookFiles:        hookFiles,
		Reg:              reg,
	})
	return r, nil
}

// prepareStores has every workspace treated the same when its tasks are opened,
// whether at the start or hours later: finished tasks reach their specs, tasks
// deleted long ago are purged, and tasks an earlier run left behind go on.
func prepareStores(ctx context.Context, wsMgr *workspace.Manager, r *runner.Runner) {
	driftTester := core.NewDriftTester(r)
	retentionDays := tombstoneRetentionDays()
	wsMgr.OnStoreOpen(func(snap workspace.Snapshot) {
		logger.Main.Info("store loaded", "path", snap.ScopedDataDir)
		places := func() []spec.Place { return wsMgr.SpecPlaces(snap.Key) }
		//nolint:contextcheck // the hook runs when a task finishes and has no caller's context
		snap.Store.OnDone = core.SpecCompletionHook(places, driftTester)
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
