// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"latere.ai/x/wallfacer/internal/apicontract"
)

// webWith returns the server of `wallfacer web` with settings.
func webWith(t *testing.T, settings map[string]string) (*http.ServeMux, string) {
	t.Helper()
	how, err := readSignIn(func(name string) string { return settings[name] })
	if err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	mux, err := newMux(t.Context(), slog.New(slog.NewTextHandler(&log, nil)), how, inMemory(), "v1.2.3", console)
	if err != nil {
		t.Fatal(err)
	}
	return mux, log.String()
}

// Without a way to sign in the page names the address to connect to: the one
// that is configured, or that which the request came to, with TLS where a proxy
// ends it, and as text only.
func TestHome_WithoutASignIn(t *testing.T) {
	for _, tt := range []struct{ own, host, proto, want string }{
		{"", "comments.example", "", "WALLFACER_COORDINATION_URL=ws://comments.example/api/coordination/ws<"},
		{"", "comments.example", "https", "WALLFACER_COORDINATION_URL=wss://comments.example/api/coordination/ws<"},
		{"", "x<script>alert(1)</script>", "", "ws://x&lt;script&gt;alert(1)&lt;/script&gt;/api/coordination/ws<"},
		{"https://comments.example/", "10.0.0.7:8080", "", "WALLFACER_COORDINATION_URL=wss://comments.example/api/coordination/ws<"},
	} {
		mux, log := webWith(t, map[string]string{"WALLFACER_URL": tt.own})
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Host = tt.host
		r.Header.Set("X-Forwarded-Proto", tt.proto)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, r)
		for _, want := range []string{tt.want, "<code>WALLFACER_SIGNIN</code>", "<code>WALLFACER_URL</code>"} {
			if body := rec.Body.String(); !strings.Contains(body, want) {
				t.Errorf("the page for %s (%s) lacks %q:\n%s", tt.host, tt.proto, want, body)
			}
		}
		if !strings.Contains(log, "WALLFACER_SIGNIN") || !strings.Contains(log, "WALLFACER_URL") {
			t.Errorf("the log does not say what to set: %s", log)
		}
	}
}

// company are the settings of a server with one service.
func company(address string) map[string]string {
	return map[string]string{
		"WALLFACER_URL": address, "WALLFACER_SIGNIN": "company",
		"WALLFACER_SIGNIN_COMPANY_ISSUER": "https://login.example.com", "WALLFACER_SIGNIN_COMPANY_CLIENT_ID": "wallfacer",
	}
}

func TestHome_IsTheConsoleOnceThereIsASignIn(t *testing.T) {
	mux, _ := webWith(t, company("https://wallfacer.example.com"))
	for _, page := range []string{"/", "/signin", "/connect", "/o/acme", "/invite/secret"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, page, nil))
		if body := rec.Body.String(); !strings.Contains(body, `window.__WALLFACER__={"server":true,"version":"v1.2.3"};`) || !strings.Contains(body, "a page") {
			t.Errorf("GET %s = %d %s", page, rec.Code, body)
		}
		// The address of an invitation is a secret.
		if got := rec.Header().Get("Referrer-Policy"); got != "same-origin" {
			t.Errorf("GET %s: Referrer-Policy = %q", page, got)
		}
	}
}

// The events and calendars of a person, what they are told, and what they record stay on
// their computer. A server for several people has no address for them, whoever asks.
func TestWeb_HasNothingOfAPerson(t *testing.T) {
	mux, _ := webWith(t, company("https://wallfacer.example.com"))
	for of, atLeast := range map[string]int{"/api/schedule": 1, "/api/calendars": 1, "/api/notices": 1, "/api/speech": 5, "/notes/{note}": 10, "/notes/{note}/sound": 6} {
		asked := 0
		for _, route := range apicontract.Routes {
			if !strings.Contains(route.Pattern, of) {
				continue
			}
			asked++
			rec := httptest.NewRecorder()
			address := strings.NewReplacer("{org}", "acme", "{workspace}", "w-1", "{note}", "n-1", "{side}", "me", "{proposal}", "p-1", "{id}", "e-1").Replace(route.Pattern)
			mux.ServeHTTP(rec, httptest.NewRequest(route.Method, address, nil))
			if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "unknown_endpoint") {
				t.Errorf("%s %s = %d %s", route.Method, route.Pattern, rec.Code, rec.Body)
			}
		}
		if asked < atLeast {
			t.Errorf("only %d routes of %s were asked for", asked, of)
		}
	}
}

func TestSettings_WarnOfAnOpenWay(t *testing.T) {
	for address, want := range map[string]bool{
		"https://wallfacer.example.com": false, "http://localhost:8080": false, "http://127.0.0.1:8080": false,
		"http://wallfacer.example.com": true, "http://10.0.0.5:8080": true,
	} {
		_, log := webWith(t, company(address))
		if got := strings.Contains(log, "does not begin with https://"); got != want {
			t.Errorf("%s: warned = %v, want %v: %s", address, got, want, log)
		}
	}
}

func TestSettings_ThatDoNotFit(t *testing.T) {
	with := func(name, value string) map[string]string {
		s := company("https://wallfacer.example.com")
		s[name] = value
		return s
	}
	for want, settings := range map[string]map[string]string{
		"WALLFACER_URL is not set":                      with("WALLFACER_URL", ""),
		"WALLFACER_URL: \"example.com\" is not":         with("WALLFACER_URL", "example.com"),
		"WALLFACER_URL: \"ftp://a\" is not":             {"WALLFACER_URL": "ftp://a"},
		"WALLFACER_SIGNIN_COMPANY_CLIENT_ID is not set": with("WALLFACER_SIGNIN_COMPANY_CLIENT_ID", ""),
	} {
		if _, err := readSignIn(func(name string) string { return settings[name] }); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want %s", err, want)
		}
	}
}

// A program that was built without the console would lead every sign-in to a page
// that is not there.
func TestWeb_NeedsThePagesToSignIn(t *testing.T) {
	settings := company("https://wallfacer.example.com")
	how, err := readSignIn(func(name string) string { return settings[name] })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := newMux(t.Context(), slog.New(slog.DiscardHandler), how, inMemory(), "", fstest.MapFS{}); err == nil {
		t.Error("the server starts without pages")
	}
	if _, err := newMux(t.Context(), slog.New(slog.DiscardHandler), signIn{}, inMemory(), "", fstest.MapFS{}); err != nil {
		t.Errorf("a server for comments alone needs no pages: %v", err)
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
