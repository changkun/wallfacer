// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/auth/latere/lateretest"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

const (
	keyGateLoopbackPeer = "127.0.0.1:52100"
	keyGateRemotePeer   = "192.168.1.20:52100"
)

// isolateKeyGateEnv empties the shell variables that decide which bearer
// tokens the instance accepts, and points the home and config directories at a temporary one. Lookup prefers a
// non-empty shell value over the env file, so without the first the
// developer's shell would decide these tests. The server's session token
// bridge writes a cookie's token into the token file under the user config
// directory (on macOS under $HOME, whatever XDG_CONFIG_HOME says), so without
// the second a request carrying a test session would overwrite the
// developer's real sign-in.
func isolateKeyGateEnv(t *testing.T) {
	t.Helper()
	for _, k := range append([]string{"WALLFACER_SERVER_API_KEY"}, signInSettings...) {
		t.Setenv(k, "")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
}

// keyGateRequest builds a GET for target from peer. bearer, when set, is
// presented as the Authorization bearer; cookies are attached as sent. The
// request context ends after a short deadline, so a streaming handler the
// gate wrongly admits returns instead of holding the test open.
func keyGateRequest(t *testing.T, target, peer, bearer string, cookies []*http.Cookie) *http.Request {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	t.Cleanup(cancel)
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	req.RemoteAddr = peer
	req.Host = "localhost:8080"
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	return req
}

// TestStart_LocalKeyGate_IdentityDoesNotReplaceKeyFromAnotherHost drives
// the assembled server stack of a local instance. A valid token for the
// instance's audience (the OAuth client id by default) and a session cookie
// the instance itself minted both carry an identity, and from a peer on
// another host neither one stands in for the server key, on the JSON API and
// on the streaming paths alike. From this machine both keep passing, which
// also proves the token and the cookie are accepted as identities, so the
// 401s are the gate's answer and not a failed validation.
func TestStart_LocalKeyGate_IdentityDoesNotReplaceKeyFromAnotherHost(t *testing.T) {
	signer, jwks := lateretest.Keys(t)
	isolateKeyGateEnv(t)
	sc, configDir := runServerOn(t, 0, "AUTH_JWKS_URL="+jwks.URL+"\n")
	key := ReadServerAPIKey(configDir)
	if key == "" {
		t.Fatal("local instance started without a server key")
	}
	token := lateretest.Token(t, signer, "u-other", "wallfacer", time.Now().Add(time.Hour))
	cookies := sessionCookies(t, 0, configDir)

	tests := []struct {
		name    string
		target  string
		peer    string
		bearer  string
		cookies []*http.Cookie
		want    int
	}{
		{"token, another host", "/api/config", keyGateRemotePeer, token, nil, http.StatusUnauthorized},
		{"token, another host, terminal", workspacetest.Address + "/terminal/ws", keyGateRemotePeer, token, nil, http.StatusUnauthorized},
		{"token, another host, task stream", workspacetest.Address + "/tasks/stream", keyGateRemotePeer, token, nil, http.StatusUnauthorized},
		{"token, another host, live", "/api/live", keyGateRemotePeer, token, nil, http.StatusUnauthorized},
		{"session, another host", "/api/config", keyGateRemotePeer, "", cookies, http.StatusUnauthorized},
		{"session, another host, terminal", workspacetest.Address + "/terminal/ws", keyGateRemotePeer, "", cookies, http.StatusUnauthorized},
		{"server key, another host", "/api/config", keyGateRemotePeer, key, nil, http.StatusOK},
		{"server key and session, another host", "/api/config", keyGateRemotePeer, key, cookies, http.StatusOK},
		{"token, this machine", "/api/config", keyGateLoopbackPeer, token, nil, http.StatusOK},
		{"session, this machine", "/api/config", keyGateLoopbackPeer, "", cookies, http.StatusOK},
		{"nothing, this machine", "/api/config", keyGateLoopbackPeer, "", nil, http.StatusUnauthorized},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := serve(sc, keyGateRequest(t, tc.target, tc.peer, tc.bearer, tc.cookies))
			if w.Code != tc.want {
				t.Errorf("GET %s with %s: status = %d, want %d; body %s", tc.target, tc.name, w.Code, tc.want, w.Body.String())
			}
		})
	}
}

// TestStart_KeyIsForThisComputerOnly holds that the page of the console has the key
// of the server only for somebody at this computer. A proxy on it, and a website
// whose name leads to it, connect from the same address.
func TestStart_KeyIsForThisComputerOnly(t *testing.T) {
	_, jwks := lateretest.Keys(t)
	isolateKeyGateEnv(t)
	sc, configDir := runServerOn(t, 0, "AUTH_JWKS_URL="+jwks.URL+"\n")
	key, cookies := ReadServerAPIKey(configDir), sessionCookies(t, 0, configDir)

	for _, tt := range []struct {
		name, peer, host string
		header           string
		want             bool
	}{
		{"by the name of this computer", keyGateLoopbackPeer, "localhost:8080", "", true},
		{"by its address", keyGateLoopbackPeer, "127.0.0.1:8080", "", true},
		{"by its address, version 6", "[::1]:52100", "[::1]:8080", "", true},
		{"without a port", keyGateLoopbackPeer, "localhost", "", true},
		{"from another computer", keyGateRemotePeer, "localhost:8080", "", false},
		{"by the name of a website", keyGateLoopbackPeer, "rebound.example:8080", "", false},
		{"through a tunnel", keyGateLoopbackPeer, "board.example.com", "X-Forwarded-For", false},
		{"through a proxy that hides the name", keyGateLoopbackPeer, "localhost:8080", "X-Forwarded-For", false},
		{"through a proxy that names itself", keyGateLoopbackPeer, "localhost:8080", "Forwarded", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ask := func(target string, cookies []*http.Cookie) *httptest.ResponseRecorder {
				req := keyGateRequest(t, target, tt.peer, "", cookies)
				req.Host = tt.host
				if tt.header != "" {
					req.Header.Set(tt.header, "203.0.113.9")
				}
				return serve(sc, req)
			}
			if got := strings.Contains(ask("/board", nil).Body.String(), key); got != tt.want {
				t.Errorf("the page has the key: %v, want %v", got, tt.want)
			}
			// Somebody who is signed in needs no key at this computer.
			want := map[bool]int{true: http.StatusOK, false: http.StatusUnauthorized}[tt.want]
			if got := ask("/api/config", cookies).Code; got != want {
				t.Errorf("signed in: status %d, want %d", got, want)
			}
		})
	}
}

// TestStart_KeyLeavesTheSandboxProxyToItsOwnCheck holds that the token of
// a sandbox gets past a server key to the proxy, which refuses any other caller.
func TestStart_KeyLeavesTheSandboxProxyToItsOwnCheck(t *testing.T) {
	signer, jwks := lateretest.Keys(t)
	isolateKeyGateEnv(t)
	t.Setenv("ANTHROPIC_API_KEY", "provider-key")
	t.Setenv("SANDBOX_PROXY_AUTH_URL", jwks.URL)
	t.Setenv("SANDBOX_PROXY_AUTH_JWKS_URL", jwks.URL)
	sc, configDir := runServerOn(t, 0, "AUTH_URL=http://127.0.0.1:1\n")

	for _, tt := range []struct {
		name, bearer string
		want         int
		code         string
	}{
		{"nobody", "", http.StatusUnauthorized, "sandbox_proxy_token_invalid"},
		{"the server key", ReadServerAPIKey(configDir), http.StatusUnauthorized, "sandbox_proxy_token_invalid"},
		{"a token without the scope", lateretest.Token(t, signer, "u-1", "wallfacer-sandbox-proxy", time.Now().Add(time.Hour)), http.StatusForbidden, "sandbox_proxy_token_forbidden"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := serve(sc, keyGateRequest(t, "/internal/sandbox-proxy/llm/anthropic/v1/messages", keyGateRemotePeer, tt.bearer, nil))
			if w.Code != tt.want || !strings.Contains(w.Body.String(), tt.code) {
				t.Errorf("status = %d %s, want %d with %s", w.Code, w.Body.String(), tt.want, tt.code)
			}
		})
	}
}

// TestStart_PagesAreForThoseWhoSeeTheWorkspace holds that the
// address of a page of a repository is given only to a person who may see its workspace.
// The file itself is opened by the address alone, on a second page of the
// page too, for which the browser sends no session.
func TestStart_PagesAreForThoseWhoSeeTheWorkspace(t *testing.T) {
	_, jwks := lateretest.Keys(t)
	isolateKeyGateEnv(t)
	sc, configDir := runServerOn(t, 0, "AUTH_JWKS_URL="+jwks.URL+"\n")
	ada := sessionCookiesOf(t, 0, configDir, "u-ada", "login-ada")
	bob := sessionCookiesOf(t, 0, configDir, "u-bob", "login-bob")
	folder := t.TempDir()
	writeFile(t, filepath.Join(folder, "deck.html"), "<h1>Deck</h1>")

	ask := func(method, target, body string, cookies []*http.Cookie) *httptest.ResponseRecorder {
		req := keyGateRequest(t, target, keyGateLoopbackPeer, "", cookies)
		req.Method, req.Body = method, io.NopCloser(strings.NewReader(body))
		req.Header.Set("Accept", "text/html")
		return serve(sc, req)
	}
	made := ask(http.MethodPost, "/api/workspaces", fmt.Sprintf(`{"name":"w","folders":[%q]}`, folder), ada)
	id := regexp.MustCompile(`"id":\s*"([^"]+)"`).FindStringSubmatch(made.Body.String())
	if id == nil {
		t.Fatalf("create a workspace: %d %s", made.Code, made.Body.String())
	}
	page := "/api/o/personal/w/" + id[1] + "/explorer/page?" + url.Values{"workspace": {folder}, "path": {filepath.Join(folder, "deck.html")}}.Encode()

	if w := ask(http.MethodGet, page, "", nil); w.Code != http.StatusUnauthorized {
		t.Errorf("the page without an account = %d %s, want 401", w.Code, w.Body.String())
	}
	if w := ask(http.MethodGet, page, "", bob); w.Code != http.StatusNotFound || strings.Contains(w.Body.String(), "/page/") {
		t.Errorf("the page for a person of another workspace = %d %s, want 404", w.Code, w.Body.String())
	}
	given := ask(http.MethodGet, page, "", ada).Body.String()
	address := regexp.MustCompile(`/page/[A-Z0-9]+/deck\.html`).FindString(given)
	if address == "" {
		t.Fatalf("the page for its owner = %s, want the address of the deck", given)
	}
	if w := ask(http.MethodGet, address, "", nil); w.Code != http.StatusOK || w.Body.String() != "<h1>Deck</h1>" {
		t.Errorf("GET %s = %d %s, want the deck", address, w.Code, w.Body.String())
	}
	if w := ask(http.MethodGet, "/page/invented/deck.html", "", ada); w.Code != http.StatusNotFound {
		t.Errorf("an invented ticket = %d %s, want 404", w.Code, w.Body.String())
	}
}
