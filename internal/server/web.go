// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"context"
	"log/slog"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"latere.ai/x/pkg/health"
	"latere.ai/x/pkg/otel"

	"latere.ai/x/wallfacer/internal/failure"
)

// Run serves `wallfacer web` at addr until the program is told to stop. It passes
// comments on specs between the people whose Wallfacer connects to it. version is
// that of this program, empty in a development build.
func Run(addr, version string) error {
	logger, shutdown, logsErr := otel.Bootstrap(context.Background(), otel.Config{ServiceName: "wallfacer-web", Version: version})
	if logsErr != nil {
		logger.Warn("otlp logs init failed; continuing on stdout", "err", logsErr)
	}
	defer func() { _ = shutdown(context.Background()) }()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", serveWebHome)
	mountCoordinator(mux, logger)
	mountWebProbes(mux, version)
	failure.MountUnknown(mux)

	// otel.Handler wraps the mux with server-request tracing/metrics and the
	// X-Trace-Id response header.
	srv := &http.Server{Addr: addr, Handler: otel.Handler(mux, "wallfacer-web")}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	slog.Info("wallfacer web started", "addr", addr)
	return otel.RunServer(ctx, srv, 10*time.Second, nil)
}

// mountWebProbes mounts the fleet's probe paths (pkg/health) on the web mux.
// The web server has no dependency a probe should gate on, so readiness is
// always ready. /healthz is the former name of /livez.
func mountWebProbes(mux *http.ServeMux, version string) {
	probes := health.Handler(health.Options{Version: version, LegacyHealthz: true})
	for _, p := range []string{"GET /livez", "GET /readyz", "GET /version", "GET /healthz"} {
		mux.Handle(p, probes)
	}
}
