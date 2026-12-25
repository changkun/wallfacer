// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/handler"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/runner"
)

// ServerConfig holds the parsed flag values for RunServer.
// Each field corresponds to a CLI flag or environment variable override.
type ServerConfig struct {
	LogFormat string
	Addr      string
	DataDir   string
	EnvFile   string
}

// ServerComponents holds the initialized server components returned by initServer.
type ServerComponents struct {
	Srv          *http.Server
	Ln           net.Listener
	Handler      *handler.Handler
	Runner       *runner.Runner
	AgentSession *agentsession.Runtime
	Ctx          context.Context
	Stop         context.CancelFunc

	// ActualPort is the TCP port the listener is bound to.
	ActualPort int

	// TelemetryShutdown flushes traces, metrics, and buffered log records.
	// Always non-nil; it is a noop when OTEL_EXPORTER_OTLP_ENDPOINT is unset.
	TelemetryShutdown func(context.Context) error
}

// shutdownTimeout is the budget for draining HTTP connections and stopping
// background workers before the process gives up and exits.
const shutdownTimeout = 5 * time.Second

// Serve runs the HTTP server on the already-bound listener until sc.Ctx is
// cancelled, then shuts everything down within shutdownTimeout. It returns nil
// on a clean stop; http.ErrServerClosed is the normal stop signal.
//
// This mirrors otel.RunServer's contract, which wallfacer cannot call directly:
// otel.RunServer owns the listen call (srv.ListenAndServe), while wallfacer
// binds its listener up front so it can fall back to a free port and feed the
// resolved host:port into the CSRF middleware and the browser it opens.
func (sc *ServerComponents) Serve() error {
	srvErr := make(chan error, 1)
	go func() {
		err := sc.Srv.Serve(sc.Ln)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		srvErr <- err
	}()

	logger.Main.Info("listening", "addr", sc.Ln.Addr().String())

	select {
	case err := <-srvErr:
		// The server stopped on its own (accept failure or an early close).
		return err
	case <-sc.Ctx.Done():
		logger.Main.Info("received shutdown signal, shutting down gracefully")
	}
	sc.Shutdown()
	return nil
}

// Shutdown performs a graceful shutdown: drains HTTP connections, waits for
// the last change of the workspace and for background runner goroutines to
// finish, and flushes telemetry.
func (sc *ServerComponents) Shutdown() {
	sc.Stop()

	logger.Main.Info("shutting down http server")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := sc.Srv.Shutdown(shutdownCtx); err != nil {
		logger.Main.Error("http server shutdown", "error", err)
	}
	// Before the agent session stops, because a change of the workspace that is
	// still on its way configures it.
	sc.Handler.Close()

	if sc.AgentSession != nil && sc.AgentSession.IsRunning() {
		logger.Main.Info("stopping agent session")
		sc.AgentSession.Stop()
	}

	logger.Main.Info("shutting down runner")
	sc.Runner.Shutdown()
	logger.Main.Info("shutdown complete")

	// Flush telemetry last so the shutdown diagnostics above are exported too.
	if sc.TelemetryShutdown != nil {
		if err := sc.TelemetryShutdown(shutdownCtx); err != nil {
			logger.Main.Error("telemetry shutdown", "error", err)
		}
	}
}

// requireClaudeOrExit fails fast when the claude CLI cannot be resolved, so
// the user-facing `run`/`desktop` commands surface an actionable message at
// startup instead of on the first task. The runner itself is built
// best-effort (see runner.NewRunner) so it stays usable for tests and
// env-config probing; this gate lives only at the command boundary.
func requireClaudeOrExit(envFile string) {
	explicit := ""
	if parsed, err := envconfig.Parse(envFile); err == nil {
		explicit = parsed.HostClaudeBinary
	}
	if err := executor.RequireClaude(explicit); err != nil {
		logger.Fatal("host sandbox backend", "error", err)
	}
}

// RunServer implements the `wallfacer run` subcommand.
// vueDist and docsFS are the embedded filesystems containing the Vue SPA
// dist (frontend/dist) and docs/ directory tree respectively.
func RunServer(configDir string, args []string, vueDist, docsFS fs.FS) {
	fs := flag.NewFlagSet("run", flag.ExitOnError)

	logFormat := fs.String("log-format", cmp.Or(os.Getenv("LOG_FORMAT"), "text"), `log output format: "text" or "json"`)
	addr := fs.String("addr", cmp.Or(os.Getenv("ADDR"), ":8080"), "listen address")
	dataDir := fs.String("data", cmp.Or(os.Getenv("DATA_DIR"), filepath.Join(configDir, "data")), "data directory")
	envFile := fs.String("env-file", cmp.Or(os.Getenv("ENV_FILE"), filepath.Join(configDir, ".env")), "env file with credentials and runtime settings")
	noBrowser := fs.Bool("no-browser", false, "do not open browser on start")
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: wallfacer run [flags]\n\n")
		fmt.Fprintf(os.Stderr, "Start the task board server and open the web UI.\n\n")
		fmt.Fprintf(os.Stderr, "Flags:\n")
		fs.PrintDefaults()
	}
	_ = fs.Parse(args)

	requireClaudeOrExit(*envFile)

	sc, err := initServer(configDir, ServerConfig{
		LogFormat: *logFormat,
		Addr:      *addr,
		DataDir:   *dataDir,
		EnvFile:   *envFile,
	}, vueDist, docsFS)
	if err != nil {
		logger.Fatal(err.Error())
	}
	defer sc.Stop()

	if !*noBrowser {
		go showBoard(sc.Ctx, browserURL(*addr, sc.ActualPort))
	}

	if err := sc.Serve(); err != nil {
		logger.Fatal("server", "error", err)
	}
}

func showBoard(ctx context.Context, url string) {
	if err := openBrowser(ctx, url); err != nil {
		logger.Main.Warn("open browser failed; open the address manually", "url", url, "error", err)
	}
}
