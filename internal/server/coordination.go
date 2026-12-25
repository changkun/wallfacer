// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"

	"latere.ai/x/pkg/authkit/jwt"
	"latere.ai/x/pkg/authkit/oidc"

	"latere.ai/x/wallfacer/internal/auth/latere"
	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/server/directory"
)

// newCoordinator returns the accept side of the coordination plane: it
// terminates the one outbound WebSocket that each instance which shares comments
// dials. The registry it feeds is in-memory and ephemeral (the single-replica
// view).
//
// Comments are the one thing the coordinator keeps instead of passing on. It
// mints the ids, stamps the principal, and fans out per org and repository.
func newCoordinator(comments coordinator.CommentStore) *coordinator.Coordinator {
	registry := coordinator.NewRegistry()
	coord := coordinator.NewCoordinator(registry)
	coord.SetCommentService(coordinator.NewCommentService(comments, registry))
	return coord
}

// withLatere connects the instances that show a token of latere.ai. The
// principal is the validated JWT, never the manifest.
func withLatere(coord *coordinator.Coordinator) http.Handler {
	return latere.Auth(webValidator(), failure.SignInRequired.Answer, http.HandlerFunc(coord.HandleWS))
}

// withOwnToken connects the instances that joined this server, by the token they
// got here. Any other token is for others to judge.
func (s *Server) withOwnToken(coord *coordinator.Coordinator, others http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		joined, err := s.edge(r)
		if errors.Is(err, directory.ErrNotFound) {
			others.ServeHTTP(w, r)
			return
		}
		if err != nil {
			failure.Internal.AnswerStranger(w, r, err)
			return
		}
		show, leave := s.board.join(joined)
		defer leave()
		coord.Serve(w, r, coordinator.Peer{
			Sub:   joined.Person.ID,
			OrgID: joined.Org.ID,
			Still: func(ctx context.Context) bool { return s.stillJoined(r.WithContext(ctx)) },
			Show:  show,
		})
	})
}

// stillJoined reports whether the computer that sent r may stay connected. A
// database that is away for a moment ends no connection: nothing can be changed
// without it, and all computers would come back at once.
func (s *Server) stillJoined(r *http.Request) bool {
	_, err := s.edge(r)
	if errors.Is(err, directory.ErrNotFound) {
		return false
	}
	if err != nil && r.Context().Err() == nil {
		slog.ErrorContext(r.Context(), "coordination: whether a computer may stay connected cannot be checked", "error", err)
	}
	return true
}

// webValidator checks the tokens of latere.ai that local instances present. Such
// a token is an actor token, which the sign-in service mints for one audience.
// An instance asks for "wallfacer" unless it is configured otherwise, and so
// does this server: without an audience, a token that a person gave to any other
// service would open the comments here.
func webValidator() *jwt.Validator {
	return latere.BuildValidator(
		oidc.Config{AuthURL: cmp.Or(os.Getenv("AUTH_URL"), "https://auth.latere.ai")},
		os.Getenv("AUTH_JWKS_URL"),
		os.Getenv("AUTH_ISSUER"),
		cmp.Or(os.Getenv("AUTH_AUDIENCE"), os.Getenv("AUTH_CLIENT_ID"), "wallfacer"),
	)
}
