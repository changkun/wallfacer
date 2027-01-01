// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"latere.ai/x/wallfacer/internal/atlatere/connection"
	"latere.ai/x/wallfacer/internal/awake"
	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/newer"
	"latere.ai/x/wallfacer/internal/pkg/folderlock"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/running"
	"latere.ai/x/wallfacer/internal/scratch"
)

// ServerConfig is what the command line says about the server to start.
type ServerConfig struct {
	LogFormat string
	LogLevel  slog.Level // of the least that is printed
	Addr      string
	DataDir   string
	EnvFile   string
	Version   string        // of this program, empty in a development build
	Awake     *awake.Keeper // keeps the computer awake; nil for one that nothing keeps awake
	Newer     *newer.Looker // looks for a newer release; nil for a server that asks nobody
	StartedIn string        // the folder that the person was in, empty when it is not known
	Commands  Commands      // that the console shows; nil when nobody can type one
}

// Commands are lines for a terminal that act on this server and not on another one of the
// computer.
type Commands interface {
	// Restore puts a backup in the place of what is there. The file can be empty.
	Restore(file string) string
	// OnNetwork starts the server on a port that other computers reach.
	OnNetwork(port int) string
}

// ServerComponents holds the initialized server components returned by Start.
type ServerComponents struct {
	Srv    *http.Server
	Ln     net.Listener
	App    *core.App
	Runner *runner.Runner
	Ctx    context.Context
	Stop   context.CancelFunc

	// ActualPort is the TCP port the listener is bound to.
	ActualPort int
	// URL is where a browser on this computer opens the console.
	URL string

	// TelemetryShutdown flushes traces, metrics, and buffered log records.
	// Always non-nil; it is a noop when OTEL_EXPORTER_OTLP_ENDPOINT is unset.
	TelemetryShutdown func(context.Context) error

	awake     *awake.Keeper
	looker    *newer.Looker
	atLatere  *connection.Keeper
	folder    *folderlock.Lock // of the configuration
	tasks     *running.Server  // has the data folder
	temporary *scratch.Folder  // what is needed only while the server runs
	loops     *sync.WaitGroup  // what works by itself until Ctx ends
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

	logger.Main.Info("Wallfacer is running at " + sc.URL)

	select {
	case err := <-srvErr:
		// The server stopped on its own (accept failure or an early close).
		return err
	case <-sc.Ctx.Done():
	}
	// A terminal that is closed sends SIGHUP twice, through its shell and again when the shell
	// has ended. The second one must not end the process before its agents.
	following := make(chan os.Signal, 1)
	signal.Notify(following, syscall.SIGHUP)
	defer signal.Stop(following)
	logger.Main.Info("received shutdown signal, shutting down gracefully")
	sc.Shutdown()
	return nil
}

// Shutdown performs a graceful shutdown: drains HTTP connections, waits for
// the automation of the workspaces and for background runner goroutines to
// finish, and flushes telemetry.
func (sc *ServerComponents) Shutdown() {
	sc.tasks.Leave()
	sc.Stop()
	if err := sc.awake.Keep(false); err != nil {
		logger.Main.Warn("the computer is still kept awake", "error", err)
	}
	sc.looker.Look(false)

	logger.Main.Info("shutting down http server")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := sc.Srv.Shutdown(shutdownCtx); err != nil {
		logger.Main.Error("http server shutdown", "error", err)
	}
	logger.Main.Info("closing the workspaces")
	sc.App.Close()

	logger.Main.Info("shutting down runner")
	sc.Runner.Shutdown()
	sc.atLatere.Stop() // an agent that works there has ended now
	sc.loops.Wait()    // they write into the folder that another server may have next
	sc.temporary.Remove()
	sc.folder.Close()
	sc.tasks.Close()
	logger.Main.Info("shutdown complete")

	// Flush telemetry last so the shutdown diagnostics above are exported too.
	if sc.TelemetryShutdown != nil {
		if err := sc.TelemetryShutdown(shutdownCtx); err != nil {
			logger.Main.Error("telemetry shutdown", "error", err)
		}
	}
}
