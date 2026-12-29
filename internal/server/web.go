// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"latere.ai/x/pkg/health"
	"latere.ai/x/pkg/otel"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/product"
	"latere.ai/x/wallfacer/internal/webserver"
)

// Run serves `neutron web` at addr until the program is told to stop. People
// sign in there when a sign-in service is configured, and their computers join
// it. It passes comments on specs between the instances that connect. console
// holds the built frontend. version is that of this program, empty in a
// development build, and renamed what [product.RenameVariables] has returned.
func Run(addr, version string, renamed []string, console fs.FS) error {
	logger, shutdown, logsErr := otel.Bootstrap(context.Background(), otel.Config{ServiceName: "wallfacer-web", Version: version})
	if logsErr != nil {
		logger.Warn("otlp logs init failed; continuing on stdout", "err", logsErr)
	}
	defer func() { _ = shutdown(context.Background()) }()
	product.SayRenamed(logger, renamed)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	how, err := readSignIn(os.Getenv)
	if err != nil {
		return err
	}
	kept, err := openStorage(ctx, logger, how.offered())
	if err != nil {
		return err
	}
	defer kept.close()
	each := dailyBackups(ctx, logger, os.Getenv("NEUTRON_BACKUP_DIR"), kept, version)
	// A sender who never ends the head of a request would hold its connection for good.
	srv := &http.Server{Addr: addr, ReadHeaderTimeout: 10 * time.Second}
	slog.Info("neutron web started", "addr", addr)
	return serve(ctx, srv, kept.turns, func(ctx context.Context) (http.Handler, error) {
		mux, err := newMux(ctx, logger, how, kept, version, console)
		if err != nil {
			return nil, err
		}
		return traced(mux), nil
	}, each)
}

// newMux returns the routes of the server. The streams and the connections of the
// computers end with ctx. Without a way to sign in it has a page that says what to set,
// and passes on the comments of whoever shows a token of latere.ai. That works beside
// every other way to sign in as well.
func newMux(ctx context.Context, log *slog.Logger, how signIn, kept storage, version string, console fs.FS) (*http.ServeMux, error) {
	mux := http.NewServeMux()
	failure.MountUnknown(mux)
	mux.Handle("GET /version", health.Handler(health.Options{Version: version}))
	coord := newCoordinator(kept.comments, kept.people)
	connect := withLatere(coord)
	if how.offered() {
		how.warn(ctx, log)
		s, err := New(ctx, kept.people, kept.boards, how.services, how.address)
		if err != nil {
			return nil, err
		}
		s.Mount(mux)
		connect = s.Connect(coord, connect)
		if err := webserver.Mount(mux, console, func(*http.Request) webserver.Settings {
			return webserver.Settings{Server: true, Version: version}
		}); err != nil {
			return nil, fmt.Errorf("the pages to sign in are missing: %w", err)
		}
	} else {
		log.WarnContext(ctx, "nobody can sign in here: set NEUTRON_URL to the address of this server and NEUTRON_SIGNIN to the services to sign in with")
		mux.Handle("GET /{$}", webHome(how.address))
	}
	mux.Handle("GET "+coordinator.Path, until(ctx, connect))
	return mux, nil
}
