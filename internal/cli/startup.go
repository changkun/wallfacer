// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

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
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/authkit/jwt"
	"latere.ai/x/pkg/authkit/oidc"
	"latere.ai/x/pkg/metrics"
	"latere.ai/x/pkg/otel"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/handler"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
)

// initServer performs the full server initialization sequence for RunServer.
// It creates the workspace manager, runner, handler,
// HTTP mux, listener, and http.Server. The caller is responsible for starting
// srv.Serve and managing the lifecycle (signals, shutdown).
func initServer(configDir string, cfg ServerConfig, vueDist, docsFS fs.FS) *ServerComponents {
	// Bootstrap telemetry before anything else logs. This registers the
	// TracerProvider and the W3C propagator for the process, which is what makes
	// the otel.Transport-wrapped clients in the handler, github, and oauth trees
	// emit client spans and send traceparent instead of resolving to noop. The
	// local colored handler is handed over as Config.Stdout so terminal output is
	// unchanged while the same records also reach the OTLP log bridge.
	baseLogger, telShutdown, telErr := otel.Bootstrap(context.Background(), otel.Config{
		ServiceName: "wallfacer",
		Version:     Version,
		Stdout:      logger.NewFormatHandler(cfg.LogFormat),
	})
	logger.Adopt(baseLogger)
	if telErr != nil {
		logger.Main.Warn("otlp logs init failed; continuing on stdout", "error", telErr)
	}

	initConfigDir(configDir, cfg.EnvFile)

	// One-time rename of the legacy <configDir>/planning state directory to
	// <configDir>/agent-sessions. Runs before any agent-session path is read.
	if moved, err := store.MigrateAgentSessionsDir(configDir); err != nil {
		logger.Main.Warn("agent-sessions dir migration failed", "error", err)
	} else if moved {
		logger.Main.Info("migrated legacy planning/ dir to agent-sessions/")
	}

	// One-time migration of the legacy path-keyed workspace-groups.json to the
	// stable-identity workspaces.json, adopting orphaned data directories as
	// dormant workspaces. Idempotent; runs before the workspace manager loads.
	migrationStamp := time.Now().UTC().Format("20060102-150405")
	if migrated, err := workspace.MigrateToWorkspaces(configDir, cfg.DataDir, migrationStamp); err != nil {
		logger.Main.Warn("workspace migration failed", "error", err)
	} else if migrated {
		logger.Main.Info("migrated workspace groups to workspaces.json")
	}

	// Workspaces start empty; the manager restores the last active set from
	// the persisted env file (WALLFACER_WORKSPACES). Users configure them
	// later via the Settings UI or PUT /api/workspaces.
	var workspaces []string
	wsMgr, err := workspace.NewManager(configDir, cfg.DataDir, cfg.EnvFile, workspaces)
	if err != nil {
		logger.Fatal("workspace manager", "error", err)
	}
	snapshot := wsMgr.Snapshot()

	worktreesDir := filepath.Join(configDir, "worktrees")
	if err := os.MkdirAll(worktreesDir, 0755); err != nil {
		logger.Fatal("create worktrees dir", "error", err)
	}

	tmpDir := filepath.Join(configDir, "tmp")
	if err := os.MkdirAll(tmpDir, 0755); err != nil {
		logger.Fatal("create tmp dir", "error", err)
	}

	codexAuthPath := ""
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		codexAuthPath = filepath.Join(home, ".codex")
	}

	envCfg := envconfig.Config{}
	if parsed, err := envconfig.Parse(cfg.EnvFile); err == nil {
		envCfg = parsed
	}

	reg := metrics.NewRegistry()

	promptsDir := filepath.Join(configDir, "prompts")
	r := runner.NewRunner(snapshot.Store, runner.RunnerConfig{
		EnvFile:            cfg.EnvFile,
		DefaultEnvFile:     filepath.Join(configDir, ".env"),
		Workspaces:         workspaces,
		WorktreesDir:       worktreesDir,
		TmpDir:             tmpDir,
		CodexAuthPath:      codexAuthPath,
		HostClaudeBinary:   envCfg.HostClaudeBinary,
		HostCodexBinary:    envCfg.HostCodexBinary,
		HostCursorBinary:   envCfg.HostCursorBinary,
		HostOpenCodeBinary: envCfg.HostOpenCodeBinary,
		HostPiBinary:       envCfg.HostPiBinary,
		AgentNice:          envCfg.AgentNice,
		MaxAgents:          envCfg.MaxAgents,
		Prompts:            prompts.NewManager(promptsDir),
		WorkspaceManager:   wsMgr,
		Reg:                reg,
	})

	r.PruneUnknownWorktrees()

	ctx, stop := signal.NotifyContext(context.Background(), shutdownSignals...)

	// Every workspace gets the same treatment when its store opens, whether it
	// is the one the server starts on or one opened hours later.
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
	// Background goroutines for worktree maintenance: GC removes stale
	// worktrees from completed/cancelled tasks; health watcher detects and
	// repairs corrupted worktree checkouts.
	go r.StartWorktreeGC(ctx)
	go r.StartWorktreeHealthWatcher(ctx)

	h := handler.NewHandler(snapshot.Store, r, configDir, workspaces, reg)

	// GitHub integration: a principal-scoped token store under the config dir
	// backs /api/github/*. The live broker (the "Latere AI" GitHub App via the
	// Latere identity service) is wired further down whenever an auth URL is
	// configured; it activates once the signed-in account has a GitHub
	// connection. Status and disconnect work against the store either way.
	if ghStore, gerr := github.NewFileStore(filepath.Join(configDir, "github")); gerr != nil {
		logger.Main.Warn("github: token store unavailable", "error", gerr)
	} else {
		h.SetGitHub(&github.Provider{Store: ghStore})
	}

	// Cloud mode: wire latere.ai sign-in. Both the WALLFACER_CLOUD flag
	// and the AUTH_* vars resolve from shell env first, .env file
	// second — users can drop everything in ~/.wallfacer/.env or export
	// them on the command line. Shell wins so `AUTH_CLIENT_ID=other
	// wallfacer run` is a clean override without editing the file.
	envFileKV, envReadErr := envconfig.ReadRaw(cfg.EnvFile)
	if errors.Is(envReadErr, envconfig.ErrSecretStore) {
		logger.Fatal("read provider credentials", "error", envReadErr)
	}
	cloudMode := envconfig.ParseBoolFlag(envconfig.Lookup(envFileKV, "WALLFACER_CLOUD"))
	// A local instance is never open: without WALLFACER_SERVER_API_KEY the
	// API would accept any request from any host the listener is reachable
	// from, so generate a per-instance key and persist it for same-machine
	// clients. The browser receives it through index.html on a loopback
	// request (see indexKeyAllowed). Cloud mode gates on the session cookie
	// and JWT instead and keeps the static key optional.
	if !cloudMode && envCfg.ServerAPIKey == "" {
		keyPath := filepath.Join(configDir, serverAPIKeyFile)
		_, statErr := os.Stat(keyPath)
		key, kerr := loadOrCreateServerAPIKey(configDir)
		if kerr != nil {
			logger.Fatal("server api key", "error", kerr)
		}
		envCfg.ServerAPIKey = key
		if statErr != nil {
			logger.Main.Info("server api key: none configured; generated one for this machine", "path", keyPath)
		} else {
			logger.Main.Info("server api key: none configured; using the generated one", "path", keyPath)
		}
	}
	var (
		jwtValidator *jwt.Validator
		authClient   *oidc.Client
	)
	// Sign-in is wired by default using the public (secret-less) "wallfacer"
	// client, so a plain `wallfacer run` presents a login button with no
	// env-var setup. Any AUTH_* value (shell or .env) overrides the defaults,
	// and a confidential client (AUTH_CLIENT_SECRET set) works unchanged.
	// WALLFACER_CLOUD only controls whether sign-in is *forced* (see ForceLogin),
	// not whether it is available.
	authCfg := oidc.Config{
		AuthURL:      envconfig.Lookup(envFileKV, "AUTH_URL"),
		ClientID:     envconfig.Lookup(envFileKV, "AUTH_CLIENT_ID"),
		ClientSecret: envconfig.Lookup(envFileKV, "AUTH_CLIENT_SECRET"),
		RedirectURL:  envconfig.Lookup(envFileKV, "AUTH_REDIRECT_URL"),
		CookieKey:    envconfig.Lookup(envFileKV, "AUTH_COOKIE_KEY"),
	}
	// An operator-set redirect URL names the address the deployment is reached
	// on; only a default derived from the listen address is tied to the port.
	redirectFromAddr := authCfg.RedirectURL == ""
	authCfg, err = resolveAuthConfig(authCfg, cfg.Addr, configDir)
	if err != nil {
		logger.Fatal("auth: resolve configuration", "error", err)
	}
	authClient = oidc.New(authCfg)
	if authClient == nil {
		logger.Fatal("auth: client construction failed; check AUTH_* configuration")
	}
	h.SetAuth(authClient)
	// Only multi-tenant cloud deployments isolate workspaces per org/principal;
	// a local single-user run keeps every workspace visible regardless of the
	// session's org label.
	h.SetCloudMode(cloudMode)

	// JWT validator for API requests that carry Authorization: Bearer
	// <jwt>. Issuer and JWKS URL fall back to AuthURL derivatives when
	// the deployment doesn't override them; the only accepted audience
	// is this service's, AUTH_AUDIENCE (default: the OAuth client id), so
	// a login token and a token minted for another service are rejected.
	// A local instance reaches this API with an actor token minted for
	// that audience from its own session.
	apiAudience := cmp.Or(envconfig.Lookup(envFileKV, "AUTH_AUDIENCE"), authCfg.ClientID)
	jwtValidator = auth.BuildValidator(
		authCfg,
		envconfig.Lookup(envFileKV, "AUTH_JWKS_URL"),
		envconfig.Lookup(envFileKV, "AUTH_ISSUER"),
		apiAudience,
	)

	// Coordination plane (dial side): hold one outbound WebSocket to the cloud
	// coordinator while signed in and opted in, for cross-machine spec-comment
	// collaboration. The connector self-gates (off by default), so this is safe
	// to start unconditionally; nothing dials until both the token and the
	// opt-in are present.
	commentRelay := handler.NewCommentRelay()
	h.SetCommentRelay(commentRelay)
	// The connector reads its token from this store; the session bridge writes the
	// UI cookie login's token into the SAME store, so signing in via the board
	// enables coordination without a separate `wallfacer auth login`.
	coordTokenStore := newCoordinationTokenStore()
	coordBridge := newSessionTokenBridge(authClient, coordTokenStore)
	coordGate := startCoordinationClient(ctx, configDir, wsMgr, commentRelay, coordTokenStore,
		authConfigForRefresh{AuthURL: authCfg.AuthURL, ClientID: authCfg.ClientID, Audience: apiAudience},
		logger.Main)
	h.SetCoordinationToggle(coordGate)
	// Signing out clears the coordination token: the connector's gate then drops
	// the live WebSocket and stops re-dialing, so nothing is pulled while signed
	// out. The token store is shared with `wallfacer auth login`, so this also
	// ends a CLI session on this machine (single-user instance).
	if coordTokenStore != nil {
		h.SetCoordinationLogout(func() {
			if err := coordTokenStore.Clear(); err != nil {
				logger.Main.Warn("coordination: clear token on logout failed", "err", err)
			}
		})
	}

	// Wire the RFC 8628 device-code sign-in driver behind /api/auth/device/*.
	// It reuses authClient (same OIDC client, so the session cookie it mints on
	// completion is encrypted with the same key the browser /callback uses) and
	// the shared file token store (so a device login also lights up the
	// coordination connector and GitHub broker, and carries over to the `latere`
	// CLI). Local mode only: cloud deployments force the /login browser flow
	// (ForceLogin) and have no writable per-user token store, so the endpoints
	// stay 503 there — which is also the signal the SPA uses to fall back to the
	// /login redirect instead of showing the device modal.
	if !cloudMode && coordTokenStore != nil {
		h.SetDeviceAuth(&handler.DeviceAuth{OIDC: authClient, Store: coordTokenStore})
	}

	// Wire the live GitHub broker: wallfacer fetches the principal's GitHub
	// token from the identity service's self endpoint using the signed-in user's
	// OIDC token (the same token the coordination connector reads). With it set,
	// the /api/github/* connect + read/write surface goes live.
	if authCfg.AuthURL != "" && coordTokenStore != nil {
		h.SetGitHubBroker(&github.HTTPBroker{
			AuthBaseURL: authCfg.AuthURL,
			TokenSource: func(context.Context) (string, error) {
				tok, err := coordTokenStore.Load()
				if err != nil || tok == nil {
					return "", err
				}
				return tok.AccessToken, nil
			},
		})
	}

	// Safety valve: disable autoimplement if any task hits the max_tokens limit,
	// which indicates context window exhaustion — continuing blindly would
	// waste budget without progress.
	r.SetStopReasonHandler(func(_ uuid.UUID, stopReason string) {
		if stopReason == "max_tokens" {
			h.SetAutoimplement(false)
		}
	})

	// Create and wire the agent-session runtime.
	p := agentsession.New(agentsession.Config{
		Backend:     r.SandboxBackend(),
		Workspaces:  snapshot.Workspaces,
		EnvFile:     cfg.EnvFile,
		Fingerprint: snapshot.Key,
		ConfigDir:   configDir,
	})
	h.SetAgentSession(p)
	r.SetAgentSession(p)

	h.StartAutoPromoter(ctx)
	h.StartAutoRetrier(ctx)
	// Ideation is now one instance of the routine primitive — its timer
	// lives inside the scheduler engine via a system:ideation routine.
	h.StartRoutineEngine(ctx)
	h.StartWaitingSyncWatcher(ctx)
	h.StartAutoTester(ctx)
	h.StartAutoSubmitter(ctx)
	h.StartAutoReview(ctx)

	reg.Gauge(
		"wallfacer_tasks_total",
		"Number of tasks grouped by status and archived flag.",
		func() []metrics.LabeledValue {
			active, ok := wsMgr.Store()
			if !ok {
				return nil
			}
			tasks, err := active.ListTasks(context.Background(), true)
			if err != nil {
				return nil
			}
			type key struct{ status, archived string }
			counts := make(map[key]int)
			for _, t := range tasks {
				counts[key{string(t.Status), fmt.Sprintf("%v", t.Archived)}]++
			}
			vals := make([]metrics.LabeledValue, 0, len(counts))
			for k, n := range counts {
				vals = append(vals, metrics.LabeledValue{
					Labels: map[string]string{"status": k.status, "archived": k.archived},
					Value:  float64(n),
				})
			}
			return vals
		},
	)
	reg.Gauge(
		"wallfacer_running_containers",
		"Number of wallfacer sandbox containers currently tracked by the container runtime.",
		func() []metrics.LabeledValue {
			containers, err := r.ListContainers()
			if err != nil {
				return []metrics.LabeledValue{{Value: 0}}
			}
			return []metrics.LabeledValue{{Value: float64(len(containers))}}
		},
	)
	reg.Gauge(
		"wallfacer_background_goroutines",
		"Number of outstanding background goroutines tracked by the runner.",
		func() []metrics.LabeledValue {
			return []metrics.LabeledValue{{Value: float64(len(r.PendingGoroutines()))}}
		},
	)
	reg.Gauge(
		"wallfacer_store_subscribers",
		"Number of active SSE subscribers listening for task state changes.",
		func() []metrics.LabeledValue {
			active, ok := wsMgr.Store()
			if !ok {
				return []metrics.LabeledValue{{Value: 0}}
			}
			return []metrics.LabeledValue{{Value: float64(active.SubscriberCount())}}
		},
	)
	reg.Gauge(
		"wallfacer_failed_tasks_by_category",
		"Number of currently-failed (non-archived) tasks grouped by failure_category.",
		func() []metrics.LabeledValue {
			active, ok := wsMgr.Store()
			if !ok {
				return nil
			}
			tasks, err := active.ListTasks(context.Background(), false)
			if err != nil {
				return nil
			}
			counts := make(map[string]int)
			for _, t := range tasks {
				if t.Status == store.TaskStatusFailed {
					cat := string(t.FailureCategory)
					if cat == "" {
						cat = "unknown"
					}
					counts[cat]++
				}
			}
			vals := make([]metrics.LabeledValue, 0, len(counts))
			for cat, n := range counts {
				vals = append(vals, metrics.LabeledValue{
					Labels: map[string]string{"category": cat},
					Value:  float64(n),
				})
			}
			return vals
		},
	)
	reg.Gauge(
		"wallfacer_circuit_breaker_open",
		"1 when the container launch circuit breaker is open (runtime unavailable), 0 when closed.",
		func() []metrics.LabeledValue {
			v := 0.0
			if r.ContainerCircuitOpen() {
				v = 1.0
			}
			return []metrics.LabeledValue{{Value: v}}
		},
	)
	reg.Counter(
		"wallfacer_autoimplement_actions_total",
		"Total number of autonomous actions taken by autoimplement watchers, by watcher and outcome.",
	)

	// Bind the listening socket. If the requested port is taken (e.g. another
	// wallfacer instance), fall back to an OS-assigned free port so the server
	// still starts rather than failing outright.
	host, _, _ := net.SplitHostPort(cfg.Addr)
	// The context bounds the address lookup alone; the listener it returns
	// lives until Shutdown closes it.
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", cfg.Addr)
	if err != nil {
		logger.Main.Warn("requested address unavailable, finding free port", "addr", cfg.Addr, "error", err)
		ln, err = lc.Listen(ctx, "tcp", net.JoinHostPort(host, "0"))
		if err != nil {
			logger.Fatal("listen", "error", err)
		}
	}

	actualHostPort := normalizeBrowserVisibleHostPort(cfg.Addr, ln.Addr())
	tcpAddr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		logger.Fatal("listen", "error", fmt.Errorf("the listener's address %s is not a TCP address", ln.Addr()))
	}
	actualPort := tcpAddr.Port

	// The default redirect URL names the requested port. On any other port the
	// issuer would return the browser, with the authorization code, to whatever
	// holds the requested one (typically another wallfacer instance), so the
	// redirect sign-in is switched off for this instance. The device-code flow
	// needs no redirect and stays as wired above.
	if redirectFromAddr {
		if reason := redirectPortMismatch(authCfg.RedirectURL, actualPort); reason != "" {
			logger.Main.Warn("auth: redirect sign-in is off for this instance: the default redirect URL does not lead to the bound port",
				"reason", reason, "redirect_url", authCfg.RedirectURL, "requested_addr", cfg.Addr, "bound_addr", ln.Addr().String())
			h.SetRedirectSignInOff(map[string]any{
				"reason":       reason,
				"redirect_url": authCfg.RedirectURL,
				"bound_port":   actualPort,
			})
		}
	}

	mux := BuildMux(h, reg, IndexViewData{ServerAPIKey: envCfg.ServerAPIKey}, docsFS, vueDist, cloudMode)

	// Middleware stack (outermost first): logging → CSRF → CookieAuth
	//   → JWT OptionalAuth → bearer auth → mux.
	// Both identity paths converge on the same *Identity context key: JWT wins
	// when a Bearer header is present (OptionalAuth runs first, downstream
	// from the cookie path), CookieAuth fills in when no Bearer was sent.
	// BearerAuth downstream accepts that identity in place of the static key
	// in cloud mode, so a cookie-only browser request succeeds in a deployment
	// that also sets WALLFACER_SERVER_API_KEY for scripts. Outside cloud mode it
	// accepts the identity only from a loopback peer: a peer on another host
	// needs the server key whatever identity it presents.
	// Sign-in is always available (the login button), but only *forced* in
	// cloud/hosted mode. A local `wallfacer run` leaves the board reachable
	// anonymously; the user signs in only if they choose to.
	var srvHandler http.Handler = mux
	if cloudMode {
		srvHandler = h.ForceLogin(mux)
	}
	srvHandler = handler.BearerAuthMiddleware(envCfg.ServerAPIKey, cloudMode)(srvHandler)
	srvHandler = auth.OptionalAuth(jwtValidator, srvHandler)
	srvHandler = auth.CookieAuth(authClient, srvHandler)
	// Mirror the UI cookie login's token into the connector's store so signing in
	// via the board enables the outbound coordination connection automatically.
	srvHandler = coordBridge.wrap(srvHandler)
	srvHandler = handler.CSRFMiddleware(actualHostPort)(srvHandler)
	// otel.Handler is the outermost wrapper: it starts the server span, sets the
	// X-Trace-Id response header, and records http.route from the matched
	// ServeMux pattern. loggingMiddleware stays inside it and keeps feeding the
	// wallfacer_* Prometheus series unchanged. It is not folded into
	// WithMetricsHook because the hook reports a status class ("2xx") while
	// wallfacer_http_requests_total is labeled with the exact status code, and
	// because probes skipped for tracing must still be counted.
	srv := &http.Server{
		Handler:     otel.Handler(loggingMiddleware(srvHandler, reg), "wallfacer", otel.WithSkip(skipTracing)),
		BaseContext: func(_ net.Listener) context.Context { return ctx },
	}

	return &ServerComponents{
		Srv:          srv,
		Ln:           ln,
		Runner:       r,
		AgentSession: p,
		Ctx:          ctx,
		Stop:         stop,
		ActualPort:   actualPort,

		TelemetryShutdown: telShutdown,
	}
}

// tombstoneRetentionDays is how long a deleted task can still be restored.
func tombstoneRetentionDays() int {
	if v, err := strconv.Atoi(os.Getenv("WALLFACER_TOMBSTONE_RETENTION_DAYS")); err == nil && v > 0 {
		return v
	}
	return constants.DefaultTombstoneRetentionDays
}
