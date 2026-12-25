// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/oauth2"
)

const (
	keyGateLoopbackPeer = "127.0.0.1:52100"
	keyGateRemotePeer   = "192.168.1.20:52100"
)

// isolateKeyGateEnv empties the shell variables that decide which bearer
// tokens the instance accepts and whether it runs in cloud mode, and points
// the home and config directories at a temporary one. Lookup prefers a
// non-empty shell value over the env file, so without the first the
// developer's shell would decide these tests. The server's session token
// bridge writes a cookie's token into the token file under the user config
// directory (on macOS under $HOME, whatever XDG_CONFIG_HOME says), so without
// the second a request carrying a test session would overwrite the
// developer's real sign-in.
func isolateKeyGateEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{
		"AUTH_URL", "AUTH_CLIENT_ID", "AUTH_AUDIENCE", "AUTH_ISSUER", "AUTH_JWKS_URL",
		"WALLFACER_CLOUD", "WALLFACER_SERVER_API_KEY",
	} {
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
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	return req
}

// TestInitServer_LocalKeyGate_IdentityDoesNotReplaceKeyFromAnotherHost drives
// the assembled server stack of a local instance. A valid token for the
// instance's audience (the OAuth client id by default) and a session cookie
// the instance itself minted both carry an identity, and from a peer on
// another host neither one stands in for the server key, on the JSON API and
// on the streaming paths alike. From this machine both keep passing, which
// also proves the token and the cookie are accepted as identities, so the
// 401s are the gate's answer and not a failed validation.
func TestInitServer_LocalKeyGate_IdentityDoesNotReplaceKeyFromAnotherHost(t *testing.T) {
	signer, jwks := mintRSAKeyAndJWKS(t)
	isolateKeyGateEnv(t)
	sc, configDir := runServerOn(t, 0, "AUTH_JWKS_URL="+jwks.URL+"\n")
	key := readServerAPIKey(configDir)
	if key == "" {
		t.Fatal("local instance started without a server key")
	}
	token := signJWTFor(t, signer, "u-other", "wallfacer", time.Now().Add(time.Hour))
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
		{"token, another host, terminal", "/api/terminal/ws", keyGateRemotePeer, token, nil, http.StatusUnauthorized},
		{"token, another host, task stream", "/api/tasks/stream", keyGateRemotePeer, token, nil, http.StatusUnauthorized},
		{"token, another host, live", "/api/live", keyGateRemotePeer, token, nil, http.StatusUnauthorized},
		{"session, another host", "/api/config", keyGateRemotePeer, "", cookies, http.StatusUnauthorized},
		{"session, another host, terminal", "/api/terminal/ws", keyGateRemotePeer, "", cookies, http.StatusUnauthorized},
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

// TestInitServer_CloudKeyGate_IdentityPassesFromAnyHost covers cloud mode,
// where sign-in is forced and data is scoped per principal: a valid token
// carries a peer on another host past a configured server key, which stays
// the credential for scripts.
func TestInitServer_CloudKeyGate_IdentityPassesFromAnyHost(t *testing.T) {
	signer, jwks := mintRSAKeyAndJWKS(t)
	isolateKeyGateEnv(t)
	const key = "cloud-script-key-0123456789abcdef0123456789abcdef"
	sc, _ := runServerOn(t, 0, "WALLFACER_CLOUD=true\nWALLFACER_SERVER_API_KEY="+key+"\nAUTH_JWKS_URL="+jwks.URL+"\n")
	token := signJWTFor(t, signer, "u-cloud", "wallfacer", time.Now().Add(time.Hour))

	if w := serve(sc, keyGateRequest(t, "/api/config", keyGateRemotePeer, token, nil)); w.Code != http.StatusOK {
		t.Errorf("GET /api/config with a token from another host: status = %d, want 200; body %s", w.Code, w.Body.String())
	}
	if w := serve(sc, keyGateRequest(t, "/api/config", keyGateRemotePeer, key, nil)); w.Code != http.StatusOK {
		t.Errorf("GET /api/config with the server key from another host: status = %d, want 200; body %s", w.Code, w.Body.String())
	}
	if w := serve(sc, keyGateRequest(t, "/api/config", keyGateRemotePeer, "", nil)); w.Code != http.StatusUnauthorized {
		t.Errorf("GET /api/config with nothing from another host: status = %d, want 401; body %s", w.Code, w.Body.String())
	}
}

// TestInitServer_CloudWithoutKey_AsksWhoIsCalling covers a cloud instance
// without a server key. Another host gets the sign-in, its pages and the health
// check without an account, and the API only with one.
func TestInitServer_CloudWithoutKey_AsksWhoIsCalling(t *testing.T) {
	signer, jwks := mintRSAKeyAndJWKS(t)
	isolateKeyGateEnv(t)
	sc, _ := runServerOn(t, 0, "WALLFACER_CLOUD=true\nAUTH_URL=http://127.0.0.1:1\nAUTH_REDIRECT_URL=https://board.example/callback\nAUTH_ISSUER=https://auth.latere.ai\nAUTH_JWKS_URL="+jwks.URL+"\n")
	token := signJWTFor(t, signer, "u-cloud", "wallfacer", time.Now().Add(time.Hour))

	for _, tt := range []struct {
		name, target, bearer string
		html                 bool
		want                 int
	}{
		{"tasks", "/api/tasks", "", false, http.StatusUnauthorized},
		{"env file", "/api/env", "", false, http.StatusUnauthorized},
		{"workspaces", "/api/workspaces", "", false, http.StatusUnauthorized},
		{"configuration", "/api/config", "", false, http.StatusUnauthorized},
		{"configuration asked for as a page", "/api/config", "", true, http.StatusUnauthorized},
		{"an empty key in the address", "/api/tasks/stream?token=", "", false, http.StatusUnauthorized},
		{"unknown address", "/api/nope", "", false, http.StatusUnauthorized},
		{"configuration with an account", "/api/config", token, false, http.StatusOK},
		{"page", "/plan", "", true, http.StatusFound},
		{"sign-in", "/login", "", true, http.StatusFound},
		{"end of the sign-in", "/callback", "", true, http.StatusFound},
		{"sign-out", "/logout", "", true, http.StatusFound},
		{"sign-out elsewhere", "/logout/notify", "", true, http.StatusOK},
		{"health", "/api/debug/health", "", false, http.StatusOK},
		{"metrics", "/metrics", "", false, http.StatusOK},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := keyGateRequest(t, tt.target, keyGateRemotePeer, tt.bearer, nil)
			if tt.html {
				req.Header.Set("Accept", "text/html")
			}
			if w := serve(sc, req); w.Code != tt.want {
				t.Errorf("GET %s = %d %s, want %d", tt.target, w.Code, w.Body.String(), tt.want)
			}
		})
	}
}

// TestInitServer_KeyLeavesTheSandboxProxyToItsOwnCheck holds that the token of
// a sandbox gets past a server key to the proxy, which refuses any other caller.
func TestInitServer_KeyLeavesTheSandboxProxyToItsOwnCheck(t *testing.T) {
	signer, jwks := mintRSAKeyAndJWKS(t)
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
		{"the server key", readServerAPIKey(configDir), http.StatusUnauthorized, "sandbox_proxy_token_invalid"},
		{"a token without the scope", signJWTFor(t, signer, "u-1", "wallfacer-sandbox-proxy", time.Now().Add(time.Hour)), http.StatusForbidden, "sandbox_proxy_token_forbidden"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := serve(sc, keyGateRequest(t, "/internal/sandbox-proxy/llm/anthropic/v1/messages", keyGateRemotePeer, tt.bearer, nil))
			if w.Code != tt.want || !strings.Contains(w.Body.String(), tt.code) {
				t.Errorf("status = %d %s, want %d with %s", w.Code, w.Body.String(), tt.want, tt.code)
			}
		})
	}
}

// TestInitServer_CloudKeepsPeopleApart holds that the identity service is asked
// for a GitHub credential with the session of the request it is for, and that
// the login file of the machine is neither used nor changed.
func TestInitServer_CloudKeepsPeopleApart(t *testing.T) {
	ids := newIdentityService(t)
	isolateKeyGateEnv(t)
	logins := ownSignIn(t)
	if err := logins.Save(&oauth2.Token{AccessToken: "login-operator", Expiry: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	const key = "key-1"
	sc, configDir := runServerOn(t, 0, "WALLFACER_CLOUD=true\nWALLFACER_SERVER_API_KEY="+key+"\nAUTH_URL="+ids.URL+"\n")
	ada := sessionCookiesOf(t, 0, configDir, "u-ada", "login-ada")
	bob := sessionCookiesOf(t, 0, configDir, "u-bob", "login-bob")
	// The key names nobody, and a token names a person who is not the one of
	// the session beside it.
	carol := signJWTFor(t, ids.key, "u-carol", "wallfacer", time.Now().Add(time.Hour))

	for _, tt := range []struct {
		name, bearer string
		cookies      []*http.Cookie
		connected    string
	}{
		{"ada", "", ada, `"connected":true`},
		{"bob", "", bob, `"connected":true`},
		{"a script with the key", key, nil, `"connected":false`},
		{"carol by token beside the session of bob", carol, bob, `"connected":false`},
	} {
		w := serve(sc, keyGateRequest(t, "/api/github/auth/status", keyGateRemotePeer, tt.bearer, tt.cookies))
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), tt.connected) {
			t.Errorf("GitHub status for %s = %d %s, want %s", tt.name, w.Code, w.Body.String(), tt.connected)
		}
	}
	if _, asked := ids.asked("/me/integrations/github/token"); !slices.Equal(asked, []string{"login-ada", "login-bob"}) {
		t.Errorf("credentials were asked for with %q, want those of Ada and Bob in turn", asked)
	}

	serve(sc, keyGateRequest(t, "/logout", keyGateRemotePeer, "", ada))
	if kept, err := logins.Load(); err != nil || kept == nil || kept.AccessToken != "login-operator" {
		t.Errorf("the login file holds %+v (%v), want it untouched", kept, err)
	}
}

// TestInitServer_CloudArtifactsAreForThoseWhoSeeTheWorkspace holds that the
// address of an artifact is given only to a person who may see its workspace.
// The file itself is opened by the address alone, on a second page of the
// artifact too, for which the browser sends no session.
func TestInitServer_CloudArtifactsAreForThoseWhoSeeTheWorkspace(t *testing.T) {
	_, jwks := mintRSAKeyAndJWKS(t)
	isolateKeyGateEnv(t)
	sc, configDir := runServerOn(t, 0, "WALLFACER_CLOUD=true\nAUTH_JWKS_URL="+jwks.URL+"\n")
	ada := sessionCookiesOf(t, 0, configDir, "u-ada", "login-ada")
	bob := sessionCookiesOf(t, 0, configDir, "u-bob", "login-bob")
	folder := t.TempDir()
	writeSpecFile(t, filepath.Join(folder, "artifacts", "deck.html"), "<h1>Deck</h1>")

	ask := func(method, target, body string, cookies []*http.Cookie) *httptest.ResponseRecorder {
		req := keyGateRequest(t, target, keyGateRemotePeer, "", cookies)
		req.Method, req.Body = method, io.NopCloser(strings.NewReader(body))
		req.Header.Set("Accept", "text/html")
		return serve(sc, req)
	}
	made := ask(http.MethodPost, "/api/workspaces", fmt.Sprintf(`{"name":"w","folders":[%q]}`, folder), ada)
	id := regexp.MustCompile(`"id":\s*"([^"]+)"`).FindStringSubmatch(made.Body.String())
	if id == nil {
		t.Fatalf("create a workspace: %d %s", made.Code, made.Body.String())
	}
	if w := ask(http.MethodPost, "/api/workspaces/"+id[1]+"/activate", "", ada); w.Code/100 != 2 {
		t.Fatalf("open the workspace: %d %s", w.Code, w.Body.String())
	}

	if w := ask(http.MethodGet, "/api/artifacts", "", nil); w.Code != http.StatusUnauthorized {
		t.Errorf("the list without an account = %d %s, want 401", w.Code, w.Body.String())
	}
	if w := ask(http.MethodGet, "/api/artifacts", "", bob); w.Code != http.StatusOK || strings.Contains(w.Body.String(), "/artifact/") {
		t.Errorf("the list for a person of another workspace = %d %s, want no address", w.Code, w.Body.String())
	}
	list := ask(http.MethodGet, "/api/artifacts", "", ada).Body.String()
	address := regexp.MustCompile(`/artifact/[A-Z0-9]+/deck\.html`).FindString(list)
	if address == "" {
		t.Fatalf("the list for its owner = %s, want the address of the deck", list)
	}
	if w := ask(http.MethodGet, address, "", nil); w.Code != http.StatusOK || w.Body.String() != "<h1>Deck</h1>" {
		t.Errorf("GET %s = %d %s, want the deck", address, w.Code, w.Body.String())
	}
	if w := ask(http.MethodGet, "/artifact/invented/deck.html", "", ada); w.Code != http.StatusNotFound {
		t.Errorf("an invented ticket = %d %s, want 404", w.Code, w.Body.String())
	}
}
