// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestWebHome_Address holds which address the page names: the one that the
// request came to, with TLS where a proxy ends it, and as text only.
func TestWebHome_Address(t *testing.T) {
	for _, tt := range []struct{ host, proto, want string }{
		{"comments.example", "", "WALLFACER_COORDINATION_URL=ws://comments.example/api/coordination/ws<"},
		{"comments.example", "https", "WALLFACER_COORDINATION_URL=wss://comments.example/api/coordination/ws<"},
		{"x<script>alert(1)</script>", "", "ws://x&lt;script&gt;alert(1)&lt;/script&gt;/api/coordination/ws<"},
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Host = tt.host
		r.Header.Set("X-Forwarded-Proto", tt.proto)
		rec := httptest.NewRecorder()
		serveWebHome(rec, r)
		if body := rec.Body.String(); !strings.Contains(body, tt.want) {
			t.Errorf("the page for %s (%s) lacks %q:\n%s", tt.host, tt.proto, tt.want, body)
		}
	}
}

// The web server serves the fleet's probe paths through pkg/health, with
// /healthz as the former name of /livez.
func TestWebProbes(t *testing.T) {
	mux := http.NewServeMux()
	mountWebProbes(mux, "")
	for _, p := range []string{"/livez", "/readyz", "/version", "/healthz"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s -> %d, want 200", p, rec.Code)
		}
	}
}
