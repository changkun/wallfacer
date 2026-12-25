// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package latere

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"latere.ai/x/pkg/authkit/oidc"

	"latere.ai/x/wallfacer/internal/auth"
)

// TestCookieAuth checks who a request is after CookieAuth. A caller a bearer
// token already identified stays that caller, whatever the cookie holds.
func TestCookieAuth(t *testing.T) {
	client := oidc.New(oidc.Config{
		AuthURL:     "https://auth.example",
		ClientID:    "wallfacer",
		RedirectURL: "https://wallfacer.example/callback",
		CookieKey:   "0123456789abcdef0123456789abcdef",
	})
	if client == nil {
		t.Fatal("oidc.New returned no client for a complete configuration")
	}
	bearer := &auth.Identity{Sub: "from-bearer"}
	cases := []struct {
		name   string
		client *oidc.Client
		id     *auth.Identity
	}{
		{"local mode, anonymous", nil, nil},
		{"local mode, identified", nil, bearer},
		{"no session, anonymous", client, nil},
		{"no session, identified", client, bearer},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			served := false
			h := CookieAuth(c.client, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				served = true
				if got, _ := auth.PrincipalFromContext(r.Context()); got != c.id {
					t.Errorf("principal = %v, want %v", got, c.id)
				}
			}))
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.AddCookie(&http.Cookie{Name: oidc.SessionCookieName, Value: "not a session"})
			if c.id != nil {
				r = r.WithContext(auth.WithIdentity(r.Context(), c.id))
			}
			h.ServeHTTP(httptest.NewRecorder(), r)
			if !served {
				t.Error("the request did not reach the next handler")
			}
		})
	}
}
