// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

func TestGetConfig_WithoutSignIn(t *testing.T) {
	t.Parallel()
	e := edgeOver(t, t.TempDir())
	req := httptest.NewRequest(http.MethodGet, "/api/config", nil)
	w := httptest.NewRecorder()
	routes(e).ServeHTTP(w, req)

	var resp map[string]any
	if err := json.UnmarshalRead(w.Body, &resp, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got, _ := resp["auth_enabled"].(bool); got {
		t.Errorf("auth_enabled = true; want false")
	}
	if _, present := resp["auth_url"]; present {
		t.Errorf("auth_url present without a sign-in; want omitted")
	}
}

func TestGetConfig_WithSignIn(t *testing.T) {
	t.Parallel()
	e := edgeOver(t, t.TempDir())
	e.account.provider = &fakeAuthProvider{}

	req := httptest.NewRequest(http.MethodGet, "/api/config", nil)
	w := httptest.NewRecorder()
	routes(e).ServeHTTP(w, req)

	var resp map[string]any
	if err := json.UnmarshalRead(w.Body, &resp, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got, _ := resp["auth_enabled"].(bool); !got {
		t.Errorf("auth_enabled = false; want true")
	}
	if got, _ := resp["auth_url"].(string); got != "https://auth.latere.ai" {
		t.Errorf("auth_url = %q; want https://auth.latere.ai", got)
	}
}

// TestGetConfig_AuthRedirectEnabled covers the flag the SPA reads before it
// sends the browser to /login: true with a provider, false once the redirect
// sign-in is switched off, and false with no provider at all.
func TestGetConfig_AuthRedirectEnabled(t *testing.T) {
	t.Parallel()
	flag := func(t *testing.T, e *Edge) bool {
		t.Helper()
		w := httptest.NewRecorder()
		routes(e).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/config", nil))
		var resp map[string]any
		if err := json.UnmarshalRead(w.Body, &resp, jsonopt.Read); err != nil {
			t.Fatalf("decode: %v", err)
		}
		got, ok := resp["auth_redirect_enabled"].(bool)
		if !ok {
			t.Fatalf("auth_redirect_enabled = %v; want a boolean", resp["auth_redirect_enabled"])
		}
		return got
	}

	e := edgeOver(t, t.TempDir())
	if flag(t, e) {
		t.Error("auth_redirect_enabled = true with no provider; want false")
	}
	e.account.provider = &fakeAuthProvider{}
	if !flag(t, e) {
		t.Error("auth_redirect_enabled = false with a provider; want true")
	}
	e.account.strayRedirect = map[string]any{"bound_port": 53211}
	if flag(t, e) {
		t.Error("auth_redirect_enabled = true although the browser cannot come back; want false")
	}
}
