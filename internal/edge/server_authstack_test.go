// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"latere.ai/x/pkg/authkit/jwt"
	"latere.ai/x/pkg/authkit/oidc"

	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/auth/latere"
	"latere.ai/x/wallfacer/internal/auth/latere/lateretest"
	"latere.ai/x/wallfacer/internal/handler"
)

// The two tests below cover the middleware-composition contract the
// server relies on: JWT OptionalAuth populates claims on
// the way in, and the downstream static-key BearerAuthMiddleware honors
// those claims as an identity source for a caller on this machine. The chain is replicated here
// (rather than standing up Start) because the real boot path needs
// the store, runner goroutines, and env files; a direct
// composition test is both faster and easier to reason about.

// stackWithValidator returns the same handler chain Start builds:
// BearerAuth wraps next, OptionalAuth wraps BearerAuth.
func stackWithValidator(t *testing.T, v *jwt.Validator, apiKey string, captured **auth.Identity) http.Handler {
	t.Helper()
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, _ := auth.PrincipalFromContext(r.Context())
		*captured = c
		w.WriteHeader(http.StatusOK)
	})
	inner := handler.BearerAuthMiddleware(apiKey)(next)
	return latere.OptionalAuth(v, inner)
}

// TestAPIRoutes_JWTWithStaticKeySet_BypassesKeyCheck confirms a JWT
// authenticates the request even when WALLFACER_SERVER_API_KEY is set,
// thanks to BearerAuth's claims bypass.
func TestAPIRoutes_JWTWithStaticKeySet_BypassesKeyCheck(t *testing.T) {
	key, jwks := lateretest.Keys(t)
	v := latere.BuildValidator(
		oidc.Config{AuthURL: jwks.URL, ClientID: "my-client"},
		jwks.URL,
		"https://auth.latere.ai",
		"",
	)

	var captured *auth.Identity
	stack := stackWithValidator(t, v, "server-api-key-value", &captured)

	tok := lateretest.Token(t, key, "user-abc", "my-client", time.Now().Add(time.Hour))
	req := httptest.NewRequest(http.MethodGet, "/api/tasks", nil)
	// The token alone, from this machine, stands in for the key.
	req.RemoteAddr = "127.0.0.1:5000"
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	stack.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (JWT bypass)", rec.Code)
	}
	if captured == nil || captured.Sub != "user-abc" {
		t.Fatalf("handler saw claims = %+v, want sub=user-abc", captured)
	}
}

// TestAPIRoutes_NoValidator holds that a nil validator leaves the check of the
// key as it is and names nobody.
func TestAPIRoutes_NoValidator(t *testing.T) {
	var captured *auth.Identity
	stack := stackWithValidator(t, nil, "server-api-key-value", &captured)

	// No validator, so the key is not taken for a token either.
	req := httptest.NewRequest(http.MethodGet, "/api/tasks", nil)
	req.Header.Set("Authorization", "Bearer server-api-key-value")
	rec := httptest.NewRecorder()
	stack.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if captured != nil {
		t.Fatalf("nobody is known without a validator, got %+v", captured)
	}
}
