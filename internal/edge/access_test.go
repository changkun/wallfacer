// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"encoding/json/v2"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/oauth2"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/apicontract"
	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// TestRefuseForeignOrigin validates the CSRF middleware's Origin/Referer checking
// across safe methods, matching/mismatching origins, and absent headers.
func TestRefuseForeignOrigin(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		method  string
		headers map[string]string
		want    int
		wantErr string
	}{
		{name: "safe method", method: http.MethodGet, want: http.StatusNoContent},
		{name: "matching origin", method: http.MethodPost, headers: map[string]string{"Origin": "http://localhost:8080"}, want: http.StatusNoContent},
		{name: "matching referer", method: http.MethodDelete, headers: map[string]string{"Referer": "http://localhost:8080/tasks/1"}, want: http.StatusNoContent},
		{name: "missing origin and referer", method: http.MethodPatch, want: http.StatusNoContent},
		{name: "mismatched origin", method: http.MethodPost, headers: map[string]string{"Origin": "http://evil.example"}, want: http.StatusForbidden, wantErr: "foreign_origin"},
		{name: "app of a task, on another port", method: http.MethodPost, headers: map[string]string{"Origin": "http://localhost:43127"}, want: http.StatusForbidden, wantErr: "foreign_origin"},
		{name: "page without an origin, as an artifact is", method: http.MethodPost, headers: map[string]string{"Origin": "null"}, want: http.StatusForbidden, wantErr: "foreign_origin"},
		{name: "malformed referer", method: http.MethodPut, headers: map[string]string{"Referer": ":"}, want: http.StatusForbidden, wantErr: "foreign_origin"},
	}

	mw := refuseForeignOrigin("localhost:8080")
	next := mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "/api/tasks", nil)
			for k, v := range tc.headers {
				req.Header.Set(k, v)
			}
			w := httptest.NewRecorder()
			next.ServeHTTP(w, req)
			if w.Code != tc.want {
				t.Fatalf("status = %d, want %d body=%s", w.Code, tc.want, w.Body.String())
			}
			if tc.wantErr == "" {
				return
			}
			var resp httpjson.ErrorEnvelope
			if err := json.UnmarshalRead(w.Body, &resp, jsonopt.Read); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if resp.Error.Code != tc.wantErr || resp.Error.Message == "" {
				t.Fatalf("error = %+v, want the code %q and a sentence", resp.Error, tc.wantErr)
			}
		})
	}
}

// TestRefuseForeignOrigin_FromAnotherMachine verifies that a browser accessing the server
// via a hostname or IP other than "localhost" is still allowed through,
// as long as Origin matches the Host header (same-origin from the browser's
// perspective).
func TestRefuseForeignOrigin_FromAnotherMachine(t *testing.T) {
	t.Parallel()
	mw := refuseForeignOrigin("localhost:8080")
	next := mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	// Simulate a browser accessing via IP: Origin and Host both say the IP.
	req := httptest.NewRequest(http.MethodPut, "/api/workspaces", nil)
	req.Host = "192.168.1.10:8080"
	req.Header.Set("Origin", "http://192.168.1.10:8080")
	w := httptest.NewRecorder()
	next.ServeHTTP(w, req)
	if w.Code != http.StatusNoContent {
		t.Fatalf("remote same-origin: status = %d, want %d body=%s", w.Code, http.StatusNoContent, w.Body.String())
	}

	// Cross-origin from a different host must still be rejected.
	req2 := httptest.NewRequest(http.MethodPut, "/api/workspaces", nil)
	req2.Host = "192.168.1.10:8080"
	req2.Header.Set("Origin", "http://evil.example")
	w2 := httptest.NewRecorder()
	next.ServeHTTP(w2, req2)
	if w2.Code != http.StatusForbidden {
		t.Fatalf("cross-origin: status = %d, want %d", w2.Code, http.StatusForbidden)
	}
}

// TestRequireKey validates bearer-token auth across public routes,
// SSE query-token paths, and standard Authorization header paths.
func TestRequireKey(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		method  string
		target  string
		headers map[string]string
		want    int
		wantErr string
	}{
		{name: "public root", method: http.MethodGet, target: "/", want: http.StatusNoContent},
		{name: "authorized api get", method: http.MethodGet, target: "/api/config", headers: map[string]string{"Authorization": "Bearer secret"}, want: http.StatusNoContent},
		{name: "missing bearer", method: http.MethodGet, target: "/api/config", want: http.StatusUnauthorized, wantErr: "unauthorized"},
		{name: "wrong bearer", method: http.MethodGet, target: "/api/config", headers: map[string]string{"Authorization": "Bearer nope"}, want: http.StatusUnauthorized, wantErr: "unauthorized"},
		{name: "bearer prefix of key", method: http.MethodGet, target: "/api/config", headers: map[string]string{"Authorization": "Bearer secre"}, want: http.StatusUnauthorized, wantErr: "unauthorized"},
		{name: "bearer key with suffix", method: http.MethodGet, target: "/api/config", headers: map[string]string{"Authorization": "Bearer secrets"}, want: http.StatusUnauthorized, wantErr: "unauthorized"},
		{name: "basic scheme with key", method: http.MethodGet, target: "/api/config", headers: map[string]string{"Authorization": "Basic secret"}, want: http.StatusUnauthorized, wantErr: "unauthorized"},
		{name: "sse wrong query token", method: http.MethodGet, target: "/api/o/local/w/one/tasks/stream?token=secre", want: http.StatusUnauthorized, wantErr: "unauthorized"},
		{name: "sse query token", method: http.MethodGet, target: "/api/o/local/w/one/tasks/stream?token=secret", want: http.StatusNoContent},
		{name: "sse header", method: http.MethodGet, target: "/api/o/local/w/one/tasks/stream", headers: map[string]string{"Authorization": "Bearer secret"}, want: http.StatusNoContent},
		{name: "query token off a stream", method: http.MethodGet, target: "/api/config?token=secret", want: http.StatusUnauthorized, wantErr: "unauthorized"},
		{name: "query token with another method", method: http.MethodPost, target: "/api/o/local/w/one/tasks/stream?token=secret", want: http.StatusUnauthorized, wantErr: "unauthorized"},
		{name: "logs sse query token", method: http.MethodGet, target: "/api/o/local/w/one/tasks/123/logs?token=secret", want: http.StatusNoContent},
	}

	mw := requireKey("secret")
	next := mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.target, nil)
			for k, v := range tc.headers {
				req.Header.Set(k, v)
			}
			w := httptest.NewRecorder()
			next.ServeHTTP(w, req)
			if w.Code != tc.want {
				t.Fatalf("status = %d, want %d body=%s", w.Code, tc.want, w.Body.String())
			}
			if tc.wantErr == "" {
				return
			}
			var resp httpjson.ErrorEnvelope
			if err := json.UnmarshalRead(w.Body, &resp, jsonopt.Read); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if resp.Error.Code != tc.wantErr || resp.Error.Message == "" {
				t.Fatalf("error = %+v, want the code %q and a sentence", resp.Error, tc.wantErr)
			}
		})
	}
}

// TestRequireKey_KeyInHeaderOrURL opens every route of the table with
// the key in the header, which each accepts, and in the address, which only the
// marked ones do.
func TestRequireKey_KeyInHeaderOrURL(t *testing.T) {
	t.Parallel()
	next := requireKey("secret")(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	open := func(route apicontract.Route, header, token string) int {
		p := strings.NewReplacer("{id}", "123", "{filename}", "turn-0001.json", "{path...}", "a/b.html").Replace(route.Pattern)
		req := httptest.NewRequest(route.Method, p+"?token="+token, nil)
		req.Header.Set("Authorization", header)
		w := httptest.NewRecorder()
		next.ServeHTTP(w, req)
		return w.Code
	}
	for _, route := range apicontract.Routes {
		inURL := http.StatusUnauthorized
		if route.KeyInURL {
			inURL = http.StatusNoContent
			if route.Method != http.MethodGet {
				t.Errorf("%s takes the key in the address but is no GET", route.FullPattern())
			}
		}
		for _, tt := range []struct {
			header, token string
			want          int
		}{
			{"Bearer secret", "", http.StatusNoContent},
			{"", "secret", inURL},
			{"", "wrong", http.StatusUnauthorized},
			{"", "", http.StatusUnauthorized},
		} {
			if got := open(route, tt.header, tt.token); got != tt.want {
				t.Errorf("%s with header %q and token %q: status %d, want %d", route.FullPattern(), tt.header, tt.token, got, tt.want)
			}
		}
	}
}

// TestStreams_AreMarkedInTheRouteTable reads the source of the handlers: one
// that opens an event stream or a WebSocket must be marked KeyInURL in the
// route table, or the console could not open it.
func TestStreams_AreMarkedInTheRouteTable(t *testing.T) {
	t.Parallel()
	marked := map[string]bool{}
	for _, route := range apicontract.Routes {
		marked[route.Name] = route.KeyInURL
	}
	var files []string
	for _, pattern := range []string{"*.go", "../handler/*.go"} {
		found, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, found...)
	}
	found := 0
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range parsed.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || !opensStream(fn.Body) {
				continue
			}
			found++
			if !marked[fn.Name.Name] {
				t.Errorf("%s: %s opens a stream, but its route is not marked KeyInURL in internal/apicontract/routes.go", file, fn.Name.Name)
			}
		}
	}
	if found == 0 {
		t.Fatal("no handler opens a stream; the check no longer sees them")
	}
}

// opensStream reports whether body calls openStream or websocket.Accept.
func opensStream(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			name := types.ExprString(call.Fun)
			found = found || name == "openStream" || name == "websocket.Accept"
		}
		return !found
	})
	return found
}

func TestRequireKey_PublicUIShell(t *testing.T) {
	t.Parallel()
	next := requireKey("generated-local-key")(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	public := []string{
		"/", "/assets/app-123.js", "/assets/app-123.css", "/fonts/ui.woff2", "/static/overview.png", "/favicon.ico",
		"/install", "/dashboard", "/agent-graph", "/agents", "/workflows", "/flows", "/routines", "/analytics",
		"/chat", "/plan", "/whiteboard", "/artifacts", "/mission", "/map", "/settings", "/docs", "/docs/guide/start",
		"/nope", "/nope/deeper", "/apiary", "/metrics", "/artifact/ticket/deck.html",
	}
	for _, target := range public {
		for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodPost} {
			t.Run(method+target, func(t *testing.T) {
				rec := httptest.NewRecorder()
				next.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
				want := http.StatusNoContent
				if method == http.MethodPost {
					want = http.StatusUnauthorized
				}
				if rec.Code != want {
					t.Fatalf("status = %d, want %d", rec.Code, want)
				}
			})
		}
	}
	for _, target := range []string{"/api/config", "/api/tasks", "/api/docs/guide", "/internal/other", "/internal/sandbox-proxy/../other", "/assets/../api/config", "//api/config", "/%61pi/config", "/api", "/api/", "/api/nope", "/logout"} {
		t.Run("protected"+target, func(t *testing.T) {
			rec := httptest.NewRecorder()
			next.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", rec.Code)
			}
		})
	}
}

// TestRequireKey_SignInRoutes covers the redirect sign-in behind the
// server key. A browser cannot put the key on a navigation, so GET /login and
// GET /callback pass for a peer on this machine, the peer the index page hands
// the key to anyway. A peer on another host stays behind the key: a sign-in it
// completed would carry its own session past the key check. /logout and
// /logout/notify clear the machine's stored token as well as the caller's
// cookie, so they keep the key for every peer.
func TestRequireKey_SignInRoutes(t *testing.T) {
	t.Parallel()
	const (
		loopback = "127.0.0.1:52100"
		remote   = "192.168.1.20:52100"
	)
	next := requireKey("generated-local-key")(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	tests := []struct {
		name   string
		method string
		target string
		peer   string
		want   int
	}{
		{"login from this machine", http.MethodGet, "/login", loopback, http.StatusNoContent},
		{"login with an org from this machine", http.MethodGet, "/login?org_id=org-b", loopback, http.StatusNoContent},
		{"callback from this machine", http.MethodGet, "/callback?code=c&state=s", loopback, http.StatusNoContent},
		{"login from this machine over IPv6", http.MethodGet, "/login", "[::1]:52100", http.StatusNoContent},
		{"login from another host", http.MethodGet, "/login", remote, http.StatusUnauthorized},
		{"callback from another host", http.MethodGet, "/callback?code=c&state=s", remote, http.StatusUnauthorized},
		{"login by POST", http.MethodPost, "/login", loopback, http.StatusUnauthorized},
		{"login by HEAD", http.MethodHead, "/login", loopback, http.StatusUnauthorized},
		{"callback by POST", http.MethodPost, "/callback", loopback, http.StatusUnauthorized},
		{"an unknown page under login", http.MethodGet, "/login/x", loopback, http.StatusNoContent},
		{"unclean path to login", http.MethodGet, "/api/../login", loopback, http.StatusUnauthorized},
		{"logout from this machine", http.MethodGet, "/logout", loopback, http.StatusUnauthorized},
		{"logout notify from this machine", http.MethodGet, "/logout/notify", loopback, http.StatusUnauthorized},
		{"api from this machine", http.MethodGet, "/api/config", loopback, http.StatusUnauthorized},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.target, nil)
			req.RemoteAddr = tc.peer
			rec := httptest.NewRecorder()
			next.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("%s %s from %s: status = %d, want %d", tc.method, tc.target, tc.peer, rec.Code, tc.want)
			}
		})
	}
}

// TestRequireKey_IdentityBypass covers a request whose context
// already carries a validated principal (populated upstream by
// latere.CookieAuth or latere.OptionalAuth). The identity stands in for the key only
// for a peer on this machine, which the index page hands the key to anyway; a
// peer on another host needs the key whatever identity it presents, on JSON
// routes and streaming paths alike.
func TestRequireKey_IdentityBypass(t *testing.T) {
	t.Parallel()
	const (
		loopback = "127.0.0.1:52100"
		remote   = "192.168.1.20:52100"
	)
	tests := []struct {
		name     string
		peer     string
		target   string
		bearer   string
		identity bool
		want     int
	}{
		{"identity, this machine", loopback, "/api/config", "", true, http.StatusNoContent},
		{"identity, this machine over IPv6", "[::1]:52100", "/api/config", "", true, http.StatusNoContent},
		{"identity, this machine, stream", loopback, "/api/o/local/w/one/terminal/ws", "", true, http.StatusNoContent},
		{"identity, another host", remote, "/api/config", "", true, http.StatusUnauthorized},
		{"identity, another host, terminal", remote, "/api/o/local/w/one/terminal/ws", "", true, http.StatusUnauthorized},
		{"identity, another host, task logs", remote, "/api/o/local/w/one/tasks/123/logs", "", true, http.StatusUnauthorized},
		{"identity, another host, logout", remote, "/logout", "", true, http.StatusUnauthorized},
		{"identity and key, another host", remote, "/api/config", "secret", true, http.StatusNoContent},
		{"identity and query key, another host, terminal", remote, "/api/o/local/w/one/terminal/ws?token=secret", "", true, http.StatusNoContent},
		{"no identity, this machine", loopback, "/api/config", "", false, http.StatusUnauthorized},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			next := requireKey("secret")(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			}))
			req := httptest.NewRequest(http.MethodGet, tc.target, nil)
			req.RemoteAddr = tc.peer
			if tc.bearer != "" {
				req.Header.Set("Authorization", "Bearer "+tc.bearer)
			}
			if tc.identity {
				req = req.WithContext(auth.WithIdentity(req.Context(), &auth.Identity{Sub: "user-xyz"}))
			}
			rec := httptest.NewRecorder()
			next.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("GET %s from %s (identity=%v): status = %d, want %d",
					tc.target, tc.peer, tc.identity, rec.Code, tc.want)
			}
		})
	}
}

// Without a key nobody holds one, and neither does the empty one of ?token=.
func TestRequireKey_WithoutAKeyAdmitsNobody(t *testing.T) {
	t.Parallel()
	next := requireKey(" ")(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	for _, target := range []string{"/api/config", "/api/live", "/api/live?token=", "/api/live?token=%20"} {
		rec := httptest.NewRecorder()
		next.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("GET %s: status = %d, want 401", target, rec.Code)
		}
	}
}

// TestMaxBytesMiddleware_AllowsSmallBody verifies that small bodies pass through.
func TestMaxBytesMiddleware_AllowsSmallBody(t *testing.T) {
	t.Parallel()
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mw := limitBody(1024)(next)
	body := strings.NewReader(`{"key":"value"}`)
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, "/", body)
	w := httptest.NewRecorder()
	mw.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for small body, got %d", w.Code)
	}
}

// TestRequirePerson_AuthConfigured verifies that with auth
// configured the middleware rejects an anonymous request (no principal) with 401
// and admits a request carrying an authenticated principal. This is the
// data-layer gate that keeps a logged-out browser from reading/writing comments
// even though the instance still holds a coordination token.
func TestRequirePerson_AuthConfigured(t *testing.T) {
	t.Parallel()
	e := &Edge{account: accountRoutes{provider: &fakeAuthProvider{}}, sharing: &coordinationGate{}}

	called := false
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})
	mw := e.requirePerson(next)

	// Anonymous: no principal in context -> 401, next not called.
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "/api/spec-comments", nil)
	w := httptest.NewRecorder()
	mw.ServeHTTP(w, req)
	if called {
		t.Error("expected next NOT called for an anonymous request")
	}
	if w.Code != http.StatusUnauthorized {
		t.Errorf("anonymous: status = %d, want 401", w.Code)
	}

	// Authenticated: principal injected -> next called, 200.
	called = false
	ctx := auth.WithIdentity(context.Background(), &auth.Identity{Sub: "user-123"})
	req2, _ := http.NewRequestWithContext(ctx, http.MethodGet, "/api/spec-comments", nil)
	w2 := httptest.NewRecorder()
	mw.ServeHTTP(w2, req2)
	if !called {
		t.Error("expected next called for an authenticated request")
	}
	if w2.Code != http.StatusOK {
		t.Errorf("authenticated: status = %d, want 200", w2.Code)
	}
}

// TestRequirePerson_LocalMode verifies that without auth configured
// (local single-user mode) the middleware is a no-op: an anonymous request still
// passes through, preserving permissive local behavior.
func TestRequirePerson_LocalMode(t *testing.T) {
	t.Parallel()
	e := &Edge{sharing: &coordinationGate{}}
	called := false
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})
	mw := e.requirePerson(next)
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "/api/spec-comments", nil)
	w := httptest.NewRecorder()
	mw.ServeHTTP(w, req)
	if !called {
		t.Error("expected next called in local mode (no auth configured)")
	}
	if w.Code != http.StatusOK {
		t.Errorf("local mode: status = %d, want 200", w.Code)
	}
}

// A computer that has joined a server goes by its own token there, so a browser
// that is signed in nowhere may comment, as it may do all else here.
func TestRequirePerson_AfterJoiningAServer(t *testing.T) {
	t.Parallel()
	e := &Edge{account: accountRoutes{provider: &fakeAuthProvider{}}, sharing: &coordinationGate{servers: commentServers{joined: &joinedServer{kept: joinedAt(t, "https://wallfacer.example.com")}}}}
	rec := httptest.NewRecorder()
	e.requirePerson(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })).
		ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/spec-comments", nil))
	if rec.Code != http.StatusNoContent {
		t.Errorf("status = %d %s, want 204", rec.Code, rec.Body)
	}
}

// Signing out, here or at the sign-in service, ends the login of the whole
// machine. The connection to the comment server then finds none, so nothing
// arrives while the person is signed out.
func TestLogout_ForgetsTheLoginOfTheMachine(t *testing.T) {
	t.Parallel()
	for name, signOut := range map[string]func(*accountRoutes) http.HandlerFunc{
		"Logout":       func(a *accountRoutes) http.HandlerFunc { return a.Logout },
		"LogoutNotify": func(a *accountRoutes) http.HandlerFunc { return a.LogoutNotify },
	} {
		tokens := &fakeTokenStore{tok: &oauth2.Token{AccessToken: "login"}}
		callRoute(t, signOut(&accountRoutes{tokens: tokens}), http.MethodGet, "/", "")
		if tokens.tok != nil {
			t.Errorf("%s left the login of the machine", name)
		}
	}
}
