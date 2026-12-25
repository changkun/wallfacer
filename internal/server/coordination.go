// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"cmp"
	"context"
	"log/slog"
	"net/http"
	"os"

	"latere.ai/x/pkg/authkit/jwt"
	"latere.ai/x/pkg/authkit/oidc"

	"latere.ai/x/wallfacer/internal/auth/latere"
	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/failure"
)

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
	mux.Handle("GET "+coordinator.Path, latere.Auth(webValidator(), failure.SignInRequired.Answer, http.HandlerFunc(coord.HandleWS)))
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
