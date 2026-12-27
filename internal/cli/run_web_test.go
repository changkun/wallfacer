// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"bufio"
	"context"
	"encoding/json/v2"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/oauth2"
	"latere.ai/x/pkg/httpjson"
	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/edge/edgetest"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/signin/signintest"
	"latere.ai/x/wallfacer/internal/speccomment"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/workspace"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// startWeb starts `wallfacer web` against ids. Its API takes the tokens issued
// for audience, or for the default one when that is empty.
func startWeb(t *testing.T, ids *identityService, audience string) *liveServer {
	t.Helper()
	webSettings(t, map[string]string{"AUTH_URL": ids.URL, "AUTH_AUDIENCE": audience})
	return startCommand(t, func(addr string) { RunWeb([]string{"-addr", addr}, edgetest.Console()) })
}

// webSettings sets the variables that `wallfacer web` reads, and clears those that
// are not among them.
func webSettings(t *testing.T, settings map[string]string) {
	t.Helper()
	for _, name := range []string{
		"AUTH_URL", "AUTH_CLIENT_ID", "AUTH_AUDIENCE", "AUTH_ISSUER", "AUTH_JWKS_URL",
		"WALLFACERD_ADDR", "WALLFACER_DATABASE_URL", "WALLFACER_DATABASE_POOL_URL", "WALLFACER_BACKUP_DIR", "WALLFACER_URL", "WALLFACER_SIGNIN",
	} {
		t.Setenv(name, "")
	}
	for name, value := range settings {
		t.Setenv(name, value)
	}
}

// startWebWithSignIn starts `wallfacer web` where people sign in with company.
func startWebWithSignIn(t *testing.T, ids *identityService) (_ *liveServer, company *signintest.Service) {
	t.Helper()
	company = signintest.New(t)
	return startWebOf(t, ids, company), company
}

// startWebOf starts `wallfacer web` for the people of company, with more variables, each as
// NAME=value. It serves once it is there.
func startWebOf(t *testing.T, ids *identityService, company *signintest.Service, more ...string) *liveServer {
	t.Helper()
	addr := freeAddress(t)
	webSettings(t, map[string]string{
		"AUTH_URL": ids.URL, "WALLFACER_URL": "http://" + addr, "WALLFACER_SIGNIN": "company",
		"WALLFACER_SIGNIN_COMPANY_ISSUER": company.URL, "WALLFACER_SIGNIN_COMPANY_NAME": "Example",
		"WALLFACER_SIGNIN_COMPANY_CLIENT_ID": company.ClientID, "WALLFACER_SIGNIN_COMPANY_CLIENT_SECRET": company.Secret,
	})
	for _, line := range more {
		name, value, _ := strings.Cut(line, "=")
		t.Setenv(name, value)
	}
	web := startCommandAt(t, addr, func() { RunWeb([]string{"-addr", addr}, edgetest.Console()) })
	waittest.For(t, 20*time.Second, func() bool {
		resp, err := http.Get(web.URL + "/readyz")
		if err != nil {
			return false
		}
		_ = resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	})
	return web
}

// A visitor is somebody with a browser at a server where they have signed in.
type visitor struct {
	http.Client
	web *liveServer
}

func arrive(t *testing.T, web *liveServer, company *signintest.Service, name string) *visitor {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	v := &visitor{Jar: jar, web: web}
	company.Next(signintest.Somebody{Subject: name, Name: name, Email: name + "@example.com"})
	resp, err := v.Get(web.URL + "/signin/company?return=/connect")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	page, err := io.ReadAll(resp.Body)
	if err != nil || resp.Request.URL.String() != web.URL+"/connect" || !strings.Contains(string(page), `<div id="app">`) {
		t.Fatalf("%s ends up at %s: %s, %v", name, resp.Request.URL, page, err)
	}
	return v
}

// ask sends a request as a page of the server would, and reads the answer into
// one that is not nil.
func (v *visitor) ask(t *testing.T, method, path, body string, into any) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, v.web.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", v.web.URL)
	resp, err := v.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	text, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode >= 300 {
		t.Fatalf("%s %s = %d %s, %v", method, path, resp.StatusCode, text, err)
	}
	if into == nil {
		return
	}
	if err := json.Unmarshal(text, into, jsonopt.Read); err != nil {
		t.Fatalf("%s %s: %s: %v", method, path, text, err)
	}
}

// TestCommand_WebSignsPeopleIn holds that the settings turn on the sign-in, its
// pages and what people do there, and that those who come with latere.ai are let
// in as before.
func TestCommand_WebSignsPeopleIn(t *testing.T) {
	ids := newIdentityService(t)
	web, company := startWebWithSignIn(t, ids)
	var services []map[string]string
	web.getJSON(t, "/api/signin", &services)
	if len(services) != 1 || services[0]["id"] != "company" || services[0]["name"] != "Example" {
		t.Errorf("services = %v", services)
	}
	web.fails(t, http.MethodGet, "/api/me", http.StatusUnauthorized, "sign_in_required")
	web.fails(t, http.MethodGet, "/api/nope", http.StatusNotFound, "unknown_endpoint")

	ada := arrive(t, web, company, "Ada")
	var me struct{ Name, Open string }
	ada.ask(t, http.MethodGet, "/api/me", "", &me)
	if me.Name != "Ada" || me.Open == "" {
		t.Errorf("got %+v", me)
	}

	web.fails(t, http.MethodGet, "/api/coordination/ws", http.StatusUnauthorized, "sign_in_required")
	web.key = ids.token(t, "wallfacer")
	if resp, body := web.do(t, http.MethodGet, "/api/coordination/ws", ""); resp.StatusCode != http.StatusUpgradeRequired {
		t.Errorf("a token of latere.ai = %d %s, want one that gets past the sign-in", resp.StatusCode, body)
	}
}

// TestCommand_WebServesCommentsAlone holds that the server has a page that says
// how to connect to it, the probes and the coordinator, and nothing else: no
// console, no sign-in of its own, no telemetry proxy.
func TestCommand_WebServesCommentsAlone(t *testing.T) {
	s := startWeb(t, newIdentityService(t), "")
	host := strings.TrimPrefix(s.URL, "http://")
	for _, tt := range []struct {
		path   string
		status int
		body   string
	}{
		{"/", http.StatusOK, "WALLFACER_COORDINATION_URL=ws://" + host + "/api/coordination/ws"},
		{"/", http.StatusOK, "WALLFACER_SIGNIN"},
		{"/signin", http.StatusNotFound, ""},
		{"/livez", http.StatusOK, ""},
		{"/readyz", http.StatusOK, ""},
		{"/board", http.StatusNotFound, ""},
		{"/install", http.StatusNotFound, ""},
		{"/login", http.StatusNotFound, ""},
		{"/callback", http.StatusNotFound, ""},
		{"/logout", http.StatusNotFound, ""},
		{"/logout/notify", http.StatusNotFound, ""},
		{"/favicon.ico", http.StatusNotFound, ""},
	} {
		if resp, body := s.do(t, http.MethodGet, tt.path, ""); resp.StatusCode != tt.status || !strings.Contains(body, tt.body) {
			t.Errorf("GET %s = %d %q, want %d %q", tt.path, resp.StatusCode, body, tt.status, tt.body)
		}
	}
	if resp, _ := s.do(t, http.MethodPost, "/v1/telemetry/v1/traces", "{}"); resp.StatusCode != http.StatusNotFound {
		t.Errorf("POST /v1/telemetry/v1/traces = %d, want 404", resp.StatusCode)
	}
	s.fails(t, http.MethodGet, "/api/me", http.StatusNotFound, "unknown_endpoint")
	s.fails(t, http.MethodGet, "/api/coordination/ws", http.StatusUnauthorized, "sign_in_required")
}

// TestCommand_WebTakesItsOwnTokens holds that a server on which no audience is
// configured takes the tokens that `wallfacer run` asks for by default, and
// none that was issued for another service.
func TestCommand_WebTakesItsOwnTokens(t *testing.T) {
	ids := newIdentityService(t)
	s := startWeb(t, ids, "")
	for audience, want := range map[string]int{
		"wallfacer":       http.StatusUpgradeRequired, // past the sign-in; this is no WebSocket
		"another-service": http.StatusUnauthorized,
	} {
		s.key = ids.token(t, audience)
		if resp, body := s.do(t, http.MethodGet, "/api/coordination/ws", ""); resp.StatusCode != want {
			t.Errorf("a token for %s = %d %s, want %d", audience, resp.StatusCode, body, want)
		}
	}
}

// TestCommand_SignInReturnsToThePage signs in from a page and follows the
// sign-in back: to that page with its query, and never to another host. Signed
// in, the browser gets the console and what it asks for first.
func TestCommand_SignInReturnsToThePage(t *testing.T) {
	ownSignIn(t)
	s := startRun(t, t.TempDir(), edgetest.Docs(), "AUTH_URL="+newIdentityService(t).URL)
	s.key = "" // the session is all that the browser has
	for _, tt := range []struct{ page, want string }{
		{"/plan?spec=specs/local/a.md&tab=2", "/plan?spec=specs/local/a.md&tab=2"},
		{"//evil.example/page", "/"},
		{"/%5Cevil.example/page", "/%5Cevil.example/page"},
	} {
		login := "/login?" + url.Values{"return_to": {tt.page}}.Encode()
		resp, _ := s.do(t, http.MethodGet, login, "")
		to, err := url.Parse(resp.Header.Get("Location"))
		if err != nil {
			t.Fatal(err)
		}
		resp, _ = s.withCookies(t, "/callback?code=c-1&state="+url.QueryEscape(to.Query().Get("state")), resp.Cookies())
		if got := resp.Header.Get("Location"); got != tt.want {
			t.Errorf("signing in from %s ends at %q, want %q", tt.page, got, tt.want)
		}
		signedIn := resp.Cookies()
		for path, want := range map[string]string{"/board": `<div id="app">`, "/api/config": `"version"`, "/api/workspaces": `[`} {
			if resp, body := s.withCookies(t, path, signedIn); resp.StatusCode != http.StatusOK || !strings.Contains(body, want) {
				t.Errorf("GET %s signed in = %d %s, want 200 with %s", path, resp.StatusCode, body, want)
			}
		}
	}
}

// TestCommand_UnknownAPIAddress holds that an address under /api/ that a server
// does not know is a failure a client can read, on either server, and never the
// page.
func TestCommand_UnknownAPIAddress(t *testing.T) {
	tests := []struct {
		name       string
		start      func(t *testing.T) *liveServer
		known      string // an address that takes no DELETE
		knownAllow string
	}{
		{"run", func(t *testing.T) *liveServer {
			ownSignIn(t)
			return startRun(t, t.TempDir(), edgetest.Docs())
		}, "/api/env", "GET, HEAD, PUT"},
		{"web", func(t *testing.T) *liveServer { return startWeb(t, newIdentityService(t), "") }, "/api/coordination/ws", "GET, HEAD"},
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

// specRepo returns a repository with the given origin, which can be read there, and one spec
// in specs/local.
func specRepo(t *testing.T, origin, specName string) string {
	t.Helper()
	repo := t.TempDir()
	testrepo.Init(t, repo)
	testrepo.AtHost(t, repo, origin, true)
	writeSpecFile(t, filepath.Join(repo, "specs", "local", specName), warnedSpec("A")+"\nA line to talk about.\n")
	return repo
}

// startSignedInRun starts a board on a repository with one spec, signed in at
// ids and pointed at the coordinator of web, or at none when web is nil, and
// returns it with the address of the workspace. lines are added to its env file.
func startSignedInRun(t *testing.T, ids *identityService, web *liveServer, lines ...string) (_ *liveServer, in string) {
	t.Helper()
	if err := ownSignIn(t).Save(&oauth2.Token{AccessToken: "login-1", Expiry: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	lines = append(lines, "AUTH_URL="+ids.URL)
	if web != nil {
		lines = append(lines, "WALLFACER_COORDINATION_URL=ws"+strings.TrimPrefix(web.URL, "http")+"/api/coordination/ws")
	}
	s, _ := startRunOnASpec(t, lines...)
	s.key = ids.token(t, "wallfacer") // comments are for a signed-in user, the key alone does not open them
	return s, "/api/o/personal/w/" + workspacetest.ID
}

// startRunOnASpec starts a board on a repository with one spec, and returns it
// with its config directory. lines are added to its env file.
func startRunOnASpec(t *testing.T, lines ...string) (_ *liveServer, dir string) {
	t.Helper()
	repo, dir := specRepo(t, "git@github.com:acme/app.git", "a.md"), t.TempDir()
	if err := workspace.SaveGroups(dir, []workspace.Workspace{{ID: workspacetest.ID, Folders: []string{repo}, DataKey: "tasks"}}); err != nil {
		t.Fatal(err)
	}
	return startRun(t, dir, edgetest.Docs(), lines...), dir
}

// TestCommand_SpecCommentOverAServerOfTheirOwn follows a board that joins a server
// while it runs: comments go there in the name of the person who confirmed it,
// with nobody signed in at latere.ai. The board says when the server no longer
// takes it, comes back after another login, and is on its own after a logout.
func TestCommand_SpecCommentOverAServerOfTheirOwn(t *testing.T) {
	ownSignIn(t)
	web, company := startWebWithSignIn(t, newIdentityService(t))
	ada := arrive(t, web, company, "Ada")
	var me struct{ ID, Open string }
	ada.ask(t, http.MethodGet, "/api/me", "", &me)
	s, dir := startRunOnASpec(t, "AUTH_URL=")
	s.waitForCoordination(t, coordination{State: "no-server"})

	in := "/api/o/local/w/" + workspacetest.ID
	connected := coordination{State: "connected", OptedIn: true, SignedIn: true}
	logInAt(t, dir, ada, me.Open)
	s.waitForCoordination(t, connected)
	events := s.commentStream(t, in)
	const comment = `{"op":"create","spec":"specs/local/a.md","body":"why?","start_line":1,"end_line":1}`
	s.comment(t, in, comment)
	if ev := nextEvent(t, events, speccomment.OpCreate); ev.Thread == nil || ev.Thread.AuthorSub != me.ID {
		t.Errorf("event = %+v, want a thread of %s", ev, me.ID)
	}
	var status struct {
		Joined struct {
			Server   string
			PersonID string `json:"person_id"`
		}
	}
	s.getJSON(t, "/api/coordination/status", &status)
	if status.Joined.Server != web.URL || status.Joined.PersonID != me.ID {
		t.Errorf("status = %+v, want %s and %s", status, web.URL, me.ID)
	}

	// The server hears of the next comment first, and does not take it.
	ada.ask(t, http.MethodDelete, "/api/me/computers/"+ada.computers(t)[0].ID, "", nil)
	if resp, body := s.do(t, http.MethodPost, in+"/spec-comments", comment); resp.StatusCode != http.StatusAccepted {
		t.Fatalf("post a comment: %d %s", resp.StatusCode, body)
	}
	s.waitForCoordination(t, coordination{State: "unauthorized", OptedIn: true, SignedIn: true})
	logInAt(t, dir, ada, me.Open)
	s.waitForCoordination(t, connected)

	// The comments were for the person who had joined.
	comments := func() (list struct{ Threads []speccomment.Thread }) {
		s.getJSON(t, in+"/spec-comments", &list)
		return list
	}
	if n := len(comments().Threads); n != 1 {
		t.Errorf("%d threads, want the one that was accepted", n)
	}
	auth(dir, "logout", "--server")
	s.waitForCoordination(t, coordination{State: "no-server"})
	waittest.For(t, 10*time.Second, func() bool { return len(comments().Threads) == 0 })
}

// TestCommand_SpecCommentRoundTrip posts a comment on one board and reads it
// back after the coordinator of the web server has stored it: on the live
// stream and in the list. Opting out ends the connection.
func TestCommand_SpecCommentRoundTrip(t *testing.T) {
	ids := newIdentityService(t)
	s, in := startSignedInRun(t, ids, startWeb(t, ids, ""))
	s.waitForCoordination(t, coordination{State: "connected", OptedIn: true, SignedIn: true})
	events := s.commentStream(t, in)

	const comment = `{"op":"create","spec":"specs/local/a.md","body":"why?","start_line":1,"end_line":1}`
	s.comment(t, in, comment)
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
	s.getJSON(t, in+"/spec-comments", &list)
	if len(list.Threads) != 1 {
		t.Fatalf("threads = %+v, want one", list.Threads)
	}
	if list.Threads[0].ID == "" || list.Threads[0].SpecPath != "specs/local/a.md" || list.Threads[0].Line != 1 ||
		len(list.Threads[0].Comments) != 1 || list.Threads[0].Comments[0].Body != "why?" || list.Threads[0].Comments[0].AuthorSub != "u-1" {
		t.Errorf("threads = %+v, want the one comment of u-1 on line 1", list.Threads)
	}

	resolve := `{"op":"resolve","spec":"specs/local/a.md","thread_id":"` + list.Threads[0].ID + `"}`
	if resp, body := s.do(t, http.MethodPost, in+"/spec-comments", resolve); resp.StatusCode != http.StatusAccepted {
		t.Fatalf("resolve the thread: %d %s", resp.StatusCode, body)
	}
	if ev := nextEvent(t, events, speccomment.OpResolve); ev.Thread == nil || !ev.Thread.Resolved || ev.Thread.ResolvedBy != "u-1" {
		t.Errorf("event = %+v, want the thread resolved by u-1", ev)
	}

	if resp, body := s.do(t, http.MethodPost, "/api/coordination/opt-in", `{"enabled":false}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("opt out: %d %s", resp.StatusCode, body)
	}
	waittest.For(t, 20*time.Second, func() bool {
		// Not about the thread, which the board forgets.
		resp, _ := s.do(t, http.MethodPost, in+"/spec-comments", comment)
		return resp.StatusCode == http.StatusServiceUnavailable
	})
	s.waitForCoordination(t, coordination{State: "opted-out", SignedIn: true})
}

// TestCommand_SpecCommentInAWorkspaceOpenedLater holds that a comment comes
// back for a repository that was not open when the board connected, and for one
// added to the open workspace afterwards.
func TestCommand_SpecCommentInAWorkspaceOpenedLater(t *testing.T) {
	ids := newIdentityService(t)
	s, first := startSignedInRun(t, ids, startWeb(t, ids, ""))
	s.waitForCoordination(t, coordination{State: "connected", OptedIn: true, SignedIn: true})
	elsewhere := s.commentStream(t, first)

	later := specRepo(t, "git@github.com:acme/later.git", "b.md")
	in := s.createWorkspace(t, later)
	in = strings.Replace(in, "/local/", "/personal/", 1)
	events := s.commentStream(t, in)
	s.commentComesBack(t, in, events, "specs/local/b.md", "github.com/acme/later")

	added := specRepo(t, "git@github.com:acme/added.git", "c.md")
	folders, err := json.Marshal(map[string]any{"folders": []string{later, added}}, jsonopt.Write)
	if err != nil {
		t.Fatal(err)
	}
	if resp, body := s.do(t, http.MethodPut, "/api/workspaces/"+path.Base(in), string(folders)); resp.StatusCode != http.StatusOK {
		t.Fatalf("add a folder: %d %s", resp.StatusCode, body)
	}
	s.commentComesBack(t, in, events, "specs/local/c.md", "github.com/acme/added")

	// The workspace that was open before hears of its own repository alone.
	s.commentComesBack(t, first, elsewhere, "specs/local/a.md", "github.com/acme/app")
}

// comment sends a comment, as soon as the board has asked the host of the repository.
func (s *liveServer) comment(t *testing.T, in, comment string) {
	t.Helper()
	waittest.For(t, 20*time.Second, func() bool {
		resp, body := s.do(t, http.MethodPost, in+"/spec-comments", comment)
		if resp.StatusCode != http.StatusAccepted && resp.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("post a comment: %d %s", resp.StatusCode, body)
		}
		return resp.StatusCode == http.StatusAccepted
	})
}

// commentComesBack comments on the spec until the comment is on the live stream.
// The coordinator drops those from before it knows the repository.
func (s *liveServer) commentComesBack(t *testing.T, in string, events <-chan speccomment.Event, spec, repo string) {
	t.Helper()
	comment := `{"op":"create","spec":"` + spec + `","body":"why?","start_line":1,"end_line":1}`
	var got speccomment.Event
	waittest.For(t, 20*time.Second, func() bool {
		s.comment(t, in, comment)
		for {
			select {
			case got = <-events:
				if got.Op == speccomment.OpCreate && got.Repo == repo {
					return true
				}
			default:
				return false
			}
		}
	})
	if got.Thread == nil || got.Thread.SpecPath != spec {
		t.Errorf("event = %+v, want the comment on %s of %s", got, spec, repo)
	}
}

// TestCommand_CoordinatorRefusesTheToken holds that a board whose token the
// coordinator refuses says so instead of connecting for ever.
func TestCommand_CoordinatorRefusesTheToken(t *testing.T) {
	ids := newIdentityService(t)
	s, _ := startSignedInRun(t, ids, startWeb(t, ids, "another-service"))
	s.waitForCoordination(t, coordination{State: "unauthorized", OptedIn: true, SignedIn: true})
}

// TestCommand_WithoutACommentServer holds that a board without a configured
// comment server says so, and that nobody is asked for a token to show to one.
func TestCommand_WithoutACommentServer(t *testing.T) {
	ids := newIdentityService(t)
	s, in := startSignedInRun(t, ids, nil)
	s.waitForCoordination(t, coordination{State: "no-server"})
	const comment = `{"op":"create","spec":"specs/local/a.md","body":"why?","start_line":1,"end_line":1}`
	if resp, body := s.do(t, http.MethodPost, in+"/spec-comments", comment); resp.StatusCode != http.StatusServiceUnavailable || !strings.Contains(body, "spec_comments_no_server") {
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
	s, _ := startSignedInRun(t, ids, startWeb(t, ids, ""), "WALLFACER_COORDINATION=0")
	s.waitForCoordination(t, coordination{State: "opted-out", SignedIn: true})
}

// commentStream reads the comment events of a workspace until the test ends.
func (s *liveServer) commentStream(t *testing.T, in string) <-chan speccomment.Event {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.URL+in+"/spec-comments/stream", nil)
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
