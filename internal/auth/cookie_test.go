// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package auth

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"testing"

	"latere.ai/x/pkg/authkit"
	"latere.ai/x/pkg/authkit/oidc"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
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
	bearer := &authkit.Identity{Sub: "from-bearer"}
	cases := []struct {
		name   string
		client *oidc.Client
		id     *authkit.Identity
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
				if got, _ := PrincipalFromContext(r.Context()); got != c.id {
					t.Errorf("principal = %v, want %v", got, c.id)
				}
			}))
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.AddCookie(&http.Cookie{Name: oidc.SessionCookieName, Value: "not a session"})
			if c.id != nil {
				r = withIdentity(r, c.id)
			}
			h.ServeHTTP(httptest.NewRecorder(), r)
			if !served {
				t.Error("the request did not reach the next handler")
			}
		})
	}
}

// TestUnauthorizedBodyIsJSON checks that a message with characters JSON
// escapes still gives a body a client can parse.
func TestUnauthorizedBodyIsJSON(t *testing.T) {
	rec := httptest.NewRecorder()
	writeUnauthorized(rec, "bad \"kid\" C:\\key\nnext\r\tend\x01")
	var body struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body, jsonopt.Read); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	if want := "bad \"kid\" C:\\key\nnext\r\tend"; body.Error != "unauthorized" || body.Message != want {
		t.Errorf("body = %+v, want error unauthorized and message %q", body, want)
	}
	if rec.Code != http.StatusUnauthorized || rec.Header().Get("Content-Type") != "application/json" {
		t.Errorf("status = %d, content type = %q", rec.Code, rec.Header().Get("Content-Type"))
	}
}
