// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"cmp"
	"context"
	"flag"
	"html/template"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"latere.ai/x/pkg/authkit/jwt"
	"latere.ai/x/pkg/authkit/oidc"
	"latere.ai/x/pkg/health"
	"latere.ai/x/pkg/otel"

	"latere.ai/x/wallfacer/internal/auth/latere"
	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/failure"
)

// RunWeb implements `wallfacer web`, the server that passes comments on specs
// between people.
func RunWeb(args []string) {
	if err := runWeb(args); err != nil {
		slog.Error("server error", "error", err)
		os.Exit(1)
	}
}

func runWeb(args []string) error {
	logger, shutdown, logsErr := otel.Bootstrap(context.Background(), otel.Config{ServiceName: "wallfacer-web", Version: Version})
	if logsErr != nil {
		logger.Warn("otlp logs init failed; continuing on stdout", "err", logsErr)
	}
	defer func() { _ = shutdown(context.Background()) }()

	fs := flag.NewFlagSet("web", flag.ExitOnError)
	addr := fs.String("addr", ":8080", "listen address")
	_ = fs.Parse(args)

	if env := os.Getenv("WALLFACERD_ADDR"); env != "" {
		*addr = env
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", serveWebHome)
	mountCoordinator(mux, logger)
	mountWebProbes(mux)
	failure.MountUnknown(mux)

	// otel.Handler wraps the mux with server-request tracing/metrics and the
	// X-Trace-Id response header.
	srv := &http.Server{Addr: *addr, Handler: otel.Handler(mux, "wallfacer-web")}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	slog.Info("wallfacer web started", "addr", *addr)
	return otel.RunServer(ctx, srv, 10*time.Second, nil)
}

// coordinatorPath is where a local instance connects.
const coordinatorPath = "/api/coordination/ws"

// mountCoordinator mounts the accept side of the coordination plane: it
// terminates the one outbound WebSocket each signed-in, opted-in local instance
// dials. The registry it feeds is in-memory and ephemeral (the single-replica
// view). It stands behind Auth, so the principal is the validated JWT, never
// the manifest.
//
// Comments are the one thing the coordinator keeps instead of passing on. They
// are in Postgres when WALLFACER_DATABASE_URL is set and in memory otherwise.
// Either way it mints the ids, stamps the principal, and fans out per org and
// repository.
func mountCoordinator(mux *http.ServeMux, logger *slog.Logger) {
	registry := coordinator.NewRegistry()
	coord := coordinator.NewCoordinator(registry)
	coord.SetCommentService(coordinator.NewCommentService(newCommentStore(context.Background(), logger), registry))
	mux.Handle("GET "+coordinatorPath, latere.Auth(webValidator(), failure.SignInRequired.Answer, http.HandlerFunc(coord.HandleWS)))
}

// webValidator checks the tokens that local instances present. Such a token is
// an actor token, which the sign-in service mints for one audience. An instance
// asks for "wallfacer" unless it is configured otherwise, and so does this
// server: without an audience, a token that a person gave to any other service
// would open the comments here.
func webValidator() *jwt.Validator {
	return latere.BuildValidator(
		oidc.Config{AuthURL: cmp.Or(os.Getenv("AUTH_URL"), "https://auth.latere.ai")},
		os.Getenv("AUTH_JWKS_URL"),
		os.Getenv("AUTH_ISSUER"),
		cmp.Or(os.Getenv("AUTH_AUDIENCE"), os.Getenv("AUTH_CLIENT_ID"), "wallfacer"),
	)
}

// webHome is all that this server shows in a browser.
var webHome = template.Must(template.New("home").Parse(`<!doctype html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Wallfacer comment server</title>
<h1>Wallfacer comment server</h1>
<p>This server shares comments on specs between people who run Wallfacer. It has no console.</p>
<p>To connect to it, start Wallfacer with this variable, or add the line to <code>~/.wallfacer/.env</code>, and sign in:</p>
<pre>WALLFACER_COORDINATION_URL={{.}}</pre>
</html>
`))

// serveWebHome says what this server is and how to connect to it.
func serveWebHome(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	_ = webHome.Execute(w, coordinatorAddress(r)) // the browser went away
}

// coordinatorAddress is the address of the coordinator as the sender of r
// reaches this server. TLS usually ends at a proxy, which says so in
// X-Forwarded-Proto.
func coordinatorAddress(r *http.Request) string {
	scheme := "ws"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "wss"
	}
	return scheme + "://" + r.Host + coordinatorPath
}

// mountWebProbes mounts the fleet's probe paths (pkg/health) on the web mux.
// The web server has no dependency a probe should gate on, so readiness is
// always ready. /healthz is the former name of /livez.
func mountWebProbes(mux *http.ServeMux) {
	probes := health.Handler(health.Options{Version: Version, LegacyHealthz: true})
	for _, p := range []string{"GET /livez", "GET /readyz", "GET /version", "GET /healthz"} {
		mux.Handle(p, probes)
	}
}
