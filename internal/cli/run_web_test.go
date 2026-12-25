// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"bufio"
	"context"
	"encoding/json/v2"
	"net/http"
	"net/url"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"golang.org/x/oauth2"

	"latere.ai/x/pkg/httpjson"
	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/speccomment"
)

// startWeb starts `wallfacer web` against ids. The tokens its API takes are
// the ones issued for audience.
func startWeb(t *testing.T, ids *identityService, audience string) *liveServer {
	t.Helper()
	for k, v := range map[string]string{
		"AUTH_URL": ids.URL, "AUTH_CLIENT_ID": "web-client", "AUTH_CLIENT_SECRET": "web-secret", "AUTH_AUDIENCE": audience,
		"AUTH_ISSUER": "", "AUTH_JWKS_URL": "", "AUTH_REDIRECT_URL": "https://web.example/callback", "AUTH_COOKIE_KEY": "cookie-key",
		"WALLFACERD_ADDR": "", "WALLFACER_DATABASE_URL": "",
	} {
		t.Setenv(k, v)
	}
	const page = `<html><title>Wallfacer</title><script src="/assets/app-1a.js"></script></html>`
	frontend := fstest.MapFS{
		"frontend/dist/index.html":       {Data: []byte(page)},
		"frontend/dist/app.html":         {Data: []byte(page)},
		"frontend/dist/assets/app-1a.js": {Data: []byte("app()")},
	}
	return startCommand(t, func(addr string) { RunWeb([]string{"-addr", addr}, frontend) })
}

func TestCommand_WebServesThePageAndProbes(t *testing.T) {
	s := startWeb(t, newIdentityService(t), "wallfacer")
	for _, tt := range []struct {
		path   string
		status int
		body   string
	}{
		{"/", http.StatusOK, "<title>Wallfacer</title>"},
		{"/board/some/route", http.StatusOK, "<title>Wallfacer</title>"},
		{"/assets/app-1a.js", http.StatusOK, "app()"},
		{"/assets/gone.js", http.StatusNotFound, ""},
		{"/favicon.ico", http.StatusNotFound, ""},
		{"/livez", http.StatusOK, ""},
		{"/readyz", http.StatusOK, ""},
	} {
		if resp, body := s.do(t, http.MethodGet, tt.path, ""); resp.StatusCode != tt.status || !strings.Contains(body, tt.body) {
			t.Errorf("GET %s = %d %q, want %d %q", tt.path, resp.StatusCode, body, tt.status, tt.body)
		}
	}
	s.fails(t, http.MethodGet, "/api/me", http.StatusUnauthorized, "sign_in_required")
	s.fails(t, http.MethodGet, "/api/coordination/ws", http.StatusUnauthorized, "sign_in_required")
}

// TestCommand_WebSignIn follows a browser through the sign-in: to the sign-in
// service, back with a code, and to the page it came from as a known user.
func TestCommand_WebSignIn(t *testing.T) {
	ids := newIdentityService(t)
	s := startWeb(t, ids, "wallfacer")

	resp, _ := s.do(t, http.MethodGet, "/login?return_to=/docs", "")
	to, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || resp.StatusCode != http.StatusFound || !strings.HasPrefix(to.String(), ids.URL+"/") {
		t.Fatalf("login = %d to %q (%v), want a redirect to the sign-in service", resp.StatusCode, to, err)
	}
	if q := to.Query(); q.Get("client_id") != "web-client" || q.Get("redirect_uri") != "https://web.example/callback" {
		t.Errorf("sign-in request = %v, want this client and its return address", q)
	}

	resp, body := s.withCookies(t, "/callback?code=c-1&state="+url.QueryEscape(to.Query().Get("state")), resp.Cookies())
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/docs" {
		t.Fatalf("callback = %d to %q: %s; want a redirect to /docs", resp.StatusCode, resp.Header.Get("Location"), body)
	}

	resp, body = s.withCookies(t, "/api/me", resp.Cookies())
	var me struct {
		Sub     string `json:"sub"`
		Name    string `json:"name"`
		AuthURL string `json:"auth_url"`
	}
	if err := json.Unmarshal([]byte(body), &me, jsonopt.Read); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("/api/me = %d %s (%v)", resp.StatusCode, body, err)
	}
	if me.Sub != "u-1" || me.Name != "Ada" || me.AuthURL != ids.URL {
		t.Errorf("/api/me = %+v, want u-1, Ada and the sign-in service", me)
	}
	if got := resp.Header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control of /api/me = %q, want no-store", got)
	}
}

// TestCommand_ForcedSignInReturnsToThePage opens a page of a hosted board while
// signed out and follows the sign-in back: to that page with its query, and
// never to another host.
func TestCommand_ForcedSignInReturnsToThePage(t *testing.T) {
	ids := newIdentityService(t)
	ownSignIn(t)
	dir := t.TempDir()
	env := filepath.Join(dir, ".env")
	for k, v := range map[string]string{
		"WALLFACER_CLOUD": "true", "AUTH_URL": ids.URL,
		"AUTH_CLIENT_ID": "", "AUTH_CLIENT_SECRET": "", "AUTH_REDIRECT_URL": "", "AUTH_COOKIE_KEY": "", "AUTH_AUDIENCE": "", "ENV_FILE": "",
	} {
		t.Setenv(k, v)
	}
	writeSpecFile(t, env, "WALLFACER_HOST_CLAUDE_BINARY="+env+"\n")
	s := startCommand(t, func(addr string) {
		RunServer(dir, []string{"-no-browser", "-addr", addr}, stubVueFS(t), testDocsFS())
	})
	for _, tt := range []struct{ page, want string }{
		{"/plan?spec=specs/local/a.md&tab=2", "/plan?spec=specs/local/a.md&tab=2"},
		{"//evil.example/page", "/"},
		{"/%5Cevil.example/page", "/%5Cevil.example/page"},
	} {
		resp, body := s.doWith(t, http.MethodGet, tt.page, "", http.Header{"Accept": {"text/html"}})
		login := resp.Header.Get("Location")
		if resp.StatusCode != http.StatusFound || !strings.HasPrefix(login, "/login") {
			t.Fatalf("GET %s signed out = %d to %q, want the sign-in: %s", tt.page, resp.StatusCode, login, body)
		}
		resp, _ = s.do(t, http.MethodGet, login, "")
		to, err := url.Parse(resp.Header.Get("Location"))
		if err != nil {
			t.Fatal(err)
		}
		resp, _ = s.withCookies(t, "/callback?code=c-1&state="+url.QueryEscape(to.Query().Get("state")), resp.Cookies())
		if got := resp.Header.Get("Location"); got != tt.want {
			t.Errorf("signing in from %s ends at %q, want %q", tt.page, got, tt.want)
		}
	}
}

// TestCommand_UnknownAPIAddress holds that an address under /api/ that a server
// does not know is a failure a client can read, on either server and with or
// without a sign-in, and never the page.
func TestCommand_UnknownAPIAddress(t *testing.T) {
	tests := []struct {
		name       string
		start      func(t *testing.T) *liveServer
		known      string // an address that takes no DELETE
		knownAllow string
	}{
		{"run", func(t *testing.T) *liveServer {
			ownSignIn(t)
			return startRun(t, t.TempDir(), testDocsFS())
		}, "/api/config", "GET, HEAD, PUT"},
		{"web", func(t *testing.T) *liveServer { return startWeb(t, newIdentityService(t), "wallfacer") }, "/api/me", "GET, HEAD"},
		{"web without a sign-in", func(t *testing.T) *liveServer {
			for _, k := range []string{"AUTH_CLIENT_ID", "WALLFACERD_ADDR", "WALLFACER_DATABASE_URL"} {
				t.Setenv(k, "")
			}
			s := startCommand(t, func(addr string) { RunWeb([]string{"-addr", addr}, stubVueFS(t)) })
			s.fails(t, http.MethodGet, "/api/me", http.StatusNotFound, "unknown_endpoint")
			return s
		}, "/api/coordination/ws", "GET, HEAD"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := tt.start(t)
			s.fails(t, http.MethodGet, "/api/nope", http.StatusNotFound, "unknown_endpoint")
			s.fails(t, http.MethodPost, "/api/nope/deeper", http.StatusNotFound, "unknown_endpoint")
			resp := s.fails(t, http.MethodDelete, tt.known, http.StatusMethodNotAllowed, "method_not_allowed")
			if got := resp.Header.Get("Allow"); got != tt.knownAllow {
				t.Errorf("DELETE %s: Allow = %q, want %q", tt.known, got, tt.knownAllow)
			}
		})
	}
}

// fails sends a request that must fail with the status and the code, and
// returns the answer.
func (s *liveServer) fails(t *testing.T, method, path string, status int, code string) *http.Response {
	t.Helper()
	resp, body := s.do(t, method, path, "")
	var failure httpjson.ErrorEnvelope
	if err := json.Unmarshal([]byte(body), &failure, jsonopt.Read); err != nil || resp.StatusCode != status || failure.Error.Code != code || failure.Error.Message == "" {
		t.Errorf("%s %s = %d %q, want %d with the code %s", method, path, resp.StatusCode, body, status, code)
	}
	return resp
}

// withCookies gets path as a browser holding cookies. They are sent by hand
// because a cookie jar keeps Secure cookies from a plain HTTP address.
func (s *liveServer) withCookies(t *testing.T, path string, cookies []*http.Cookie) (*http.Response, string) {
	t.Helper()
	pairs := make([]string, 0, len(cookies))
	for _, c := range cookies {
		if c.MaxAge >= 0 && c.Value != "" {
			pairs = append(pairs, c.Name+"="+c.Value)
		}
	}
	return s.doWith(t, http.MethodGet, path, "", http.Header{"Cookie": {strings.Join(pairs, "; ")}})
}

// coordination is the answer of GET /api/coordination/status.
type coordination struct {
	State    string `json:"state"`
	OptedIn  bool   `json:"opted_in"`
	SignedIn bool   `json:"signed_in"`
}

func (s *liveServer) waitForCoordination(t *testing.T, want coordination) {
	t.Helper()
	waittest.For(t, 20*time.Second, func() bool {
		var got coordination
		s.getJSON(t, "/api/coordination/status", &got)
		return got == want
	})
}

// specRepo returns a repository with the given origin and one spec in
// specs/local.
func specRepo(t *testing.T, origin, specName string) string {
	t.Helper()
	repo := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", origin}} {
		if out, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	writeSpecFile(t, filepath.Join(repo, "specs", "local", specName), warnedSpec("A")+"\nA line to talk about.\n")
	return repo
}

// startSignedInRun starts a board on a repository with one spec, signed in at
// ids and pointed at the coordinator of web, or at none when web is nil. lines
// are added to its env file.
func startSignedInRun(t *testing.T, ids *identityService, web *liveServer, lines ...string) *liveServer {
	t.Helper()
	repo, dir := specRepo(t, "git@github.com:acme/app.git", "a.md"), t.TempDir()
	groups, err := json.Marshal([]map[string]any{{"workspaces": []string{repo}}}, jsonopt.Write)
	if err != nil {
		t.Fatal(err)
	}
	writeSpecFile(t, filepath.Join(dir, "workspace-groups.json"), string(groups))
	if err := ownSignIn(t).Save(&oauth2.Token{AccessToken: "login-1", Expiry: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	lines = append(lines, "AUTH_URL="+ids.URL)
	if web != nil {
		lines = append(lines, "WALLFACER_COORDINATION_URL=ws"+strings.TrimPrefix(web.URL, "http")+"/api/coordination/ws")
	}
	s := startRun(t, dir, testDocsFS(), lines...)
	s.key = ids.token(t, "wallfacer") // comments are for a signed-in user, the key alone does not open them
	return s
}

// TestCommand_SpecCommentRoundTrip posts a comment on one board and reads it
// back after the coordinator of the web server has stored it: on the live
// stream and in the list. Opting out ends the connection.
func TestCommand_SpecCommentRoundTrip(t *testing.T) {
	ids := newIdentityService(t)
	s := startSignedInRun(t, ids, startWeb(t, ids, "wallfacer"))
	s.waitForCoordination(t, coordination{State: "connected", OptedIn: true, SignedIn: true})
	events := s.commentStream(t)

	const comment = `{"op":"create","spec":"specs/local/a.md","body":"why?","start_line":1,"end_line":1}`
	if resp, body := s.do(t, http.MethodPost, "/api/spec-comments", comment); resp.StatusCode != http.StatusAccepted {
		t.Fatalf("post a comment: %d %s", resp.StatusCode, body)
	}
	if ev := nextEvent(t, events, speccomment.OpCreate); ev.Repo != "github.com/acme/app" || ev.Thread == nil || ev.Thread.AuthorSub != "u-1" {
		t.Errorf("event = %+v, want the new thread of u-1", ev)
	}

	var list struct {
		Threads []struct {
			ID       string                `json:"id"`
			SpecPath string                `json:"spec_path"`
			Line     int                   `json:"line"`
			Comments []speccomment.Comment `json:"comments"`
		} `json:"threads"`
	}
	s.getJSON(t, "/api/spec-comments", &list)
	if len(list.Threads) != 1 {
		t.Fatalf("threads = %+v, want one", list.Threads)
	}
	if list.Threads[0].ID == "" || list.Threads[0].SpecPath != "specs/local/a.md" || list.Threads[0].Line != 1 ||
		len(list.Threads[0].Comments) != 1 || list.Threads[0].Comments[0].Body != "why?" || list.Threads[0].Comments[0].AuthorSub != "u-1" {
		t.Errorf("threads = %+v, want the one comment of u-1 on line 1", list.Threads)
	}

	resolve := `{"op":"resolve","spec":"specs/local/a.md","thread_id":"` + list.Threads[0].ID + `"}`
	if resp, body := s.do(t, http.MethodPost, "/api/spec-comments", resolve); resp.StatusCode != http.StatusAccepted {
		t.Fatalf("resolve the thread: %d %s", resp.StatusCode, body)
	}
	if ev := nextEvent(t, events, speccomment.OpResolve); ev.Thread == nil || !ev.Thread.Resolved || ev.Thread.ResolvedBy != "u-1" {
		t.Errorf("event = %+v, want the thread resolved by u-1", ev)
	}

	if resp, body := s.do(t, http.MethodPost, "/api/coordination/opt-in", `{"enabled":false}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("opt out: %d %s", resp.StatusCode, body)
	}
	waittest.For(t, 20*time.Second, func() bool {
		resp, _ := s.do(t, http.MethodPost, "/api/spec-comments", resolve)
		return resp.StatusCode == http.StatusServiceUnavailable
	})
	s.waitForCoordination(t, coordination{State: "opted-out", SignedIn: true})
}

// TestCommand_SpecCommentInAWorkspaceOpenedLater holds that a comment comes
// back for a repository that was not open when the board connected, and for one
// added to the open workspace afterwards.
func TestCommand_SpecCommentInAWorkspaceOpenedLater(t *testing.T) {
	ids := newIdentityService(t)
	s := startSignedInRun(t, ids, startWeb(t, ids, "wallfacer"))
	s.waitForCoordination(t, coordination{State: "connected", OptedIn: true, SignedIn: true})
	events := s.commentStream(t)

	later := specRepo(t, "git@github.com:acme/later.git", "b.md")
	id := s.openWorkspace(t, later)
	s.commentComesBack(t, events, "specs/local/b.md", "github.com/acme/later")

	added := specRepo(t, "git@github.com:acme/added.git", "c.md")
	folders, err := json.Marshal(map[string]any{"folders": []string{later, added}}, jsonopt.Write)
	if err != nil {
		t.Fatal(err)
	}
	if resp, body := s.do(t, http.MethodPut, "/api/workspaces/"+id, string(folders)); resp.StatusCode != http.StatusOK {
		t.Fatalf("add a folder: %d %s", resp.StatusCode, body)
	}
	s.commentComesBack(t, events, "specs/local/c.md", "github.com/acme/added")
}

// commentComesBack waits until the coordinator knows repo, comments on the
// spec and waits for the comment on the live stream.
func (s *liveServer) commentComesBack(t *testing.T, events <-chan speccomment.Event, spec, repo string) {
	t.Helper()
	for known := false; !known; {
		known = nextEvent(t, events, speccomment.OpSync).Repo == repo
	}
	comment := `{"op":"create","spec":"` + spec + `","body":"why?","start_line":1,"end_line":1}`
	if resp, body := s.do(t, http.MethodPost, "/api/spec-comments", comment); resp.StatusCode != http.StatusAccepted {
		t.Fatalf("comment on %s: %d %s", spec, resp.StatusCode, body)
	}
	if ev := nextEvent(t, events, speccomment.OpCreate); ev.Repo != repo || ev.Thread == nil || ev.Thread.SpecPath != spec {
		t.Errorf("event = %+v, want the comment on %s of %s", ev, spec, repo)
	}
}

// TestCommand_CoordinatorRefusesTheToken holds that a board whose token the
// coordinator refuses says so instead of connecting for ever.
func TestCommand_CoordinatorRefusesTheToken(t *testing.T) {
	ids := newIdentityService(t)
	s := startSignedInRun(t, ids, startWeb(t, ids, "another-service"))
	s.waitForCoordination(t, coordination{State: "unauthorized", OptedIn: true, SignedIn: true})
}

// TestCommand_WithoutACommentServer holds that a board without a configured
// comment server says so, and that nobody is asked for a token to show to one.
func TestCommand_WithoutACommentServer(t *testing.T) {
	ids := newIdentityService(t)
	s := startSignedInRun(t, ids, nil)
	s.waitForCoordination(t, coordination{State: "no-server"})
	const comment = `{"op":"create","spec":"specs/local/a.md","body":"why?","start_line":1,"end_line":1}`
	if resp, body := s.do(t, http.MethodPost, "/api/spec-comments", comment); resp.StatusCode != http.StatusServiceUnavailable || !strings.Contains(body, "spec_comments_no_server") {
		t.Errorf("a comment without a server = %d %s, want 503 with spec_comments_no_server", resp.StatusCode, body)
	}
	if _, bearers := ids.asked("/actor-tokens"); len(bearers) != 0 {
		t.Errorf("asked for %d tokens for a comment server that does not exist", len(bearers))
	}
}

// TestCommand_CoordinationOffInTheEnvFile holds that the switch counts in the
// env file as it does in the environment.
func TestCommand_CoordinationOffInTheEnvFile(t *testing.T) {
	ids := newIdentityService(t)
	s := startSignedInRun(t, ids, startWeb(t, ids, "wallfacer"), "WALLFACER_COORDINATION=0")
	s.waitForCoordination(t, coordination{State: "opted-out", SignedIn: true})
}

// commentStream reads the board's comment events until the test ends.
func (s *liveServer) commentStream(t *testing.T) <-chan speccomment.Event {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.URL+"/api/spec-comments/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+s.key)
	client := &http.Client{Transport: &http.Transport{}}
	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		cancel()
		t.Fatalf("open the comment stream: %v %v", resp, err)
	}
	events, done := make(chan speccomment.Event, 8), make(chan struct{})
	go func() {
		defer close(done)
		defer func() { _ = resp.Body.Close() }()
		for lines := bufio.NewScanner(resp.Body); lines.Scan(); {
			data, ok := strings.CutPrefix(lines.Text(), "data: ")
			var ev speccomment.Event
			if ok && json.Unmarshal([]byte(data), &ev, jsonopt.Read) == nil {
				select {
				case events <- ev:
				case <-ctx.Done():
				}
			}
		}
	}()
	t.Cleanup(func() { cancel(); <-done; client.CloseIdleConnections() })
	return events
}

// nextEvent waits for the next event of the kind op and skips others.
func nextEvent(t *testing.T, events <-chan speccomment.Event, op string) speccomment.Event {
	t.Helper()
	deadline := time.After(20 * time.Second)
	for {
		select {
		case ev := <-events:
			if ev.Op == op {
				return ev
			}
		case <-deadline:
			t.Fatalf("no %s event on the stream", op)
		}
	}
}
