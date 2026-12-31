// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/auth/latere/lateretest"
	"latere.ai/x/wallfacer/internal/auth/latere/login"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// localPage is the console of a server, open in a browser on the same computer. A page without
// the key of the server is one of another website.
type localPage struct {
	t      *testing.T
	server *ServerComponents
	key    string
}

func (p localPage) send(method, target, body string) *httptest.ResponseRecorder {
	p.t.Helper()
	return p.sendWith(method, target, body, nil)
}

// sendWith is send with more headers, as the browser adds them.
func (p localPage) sendWith(method, target, body string, headers map[string]string) *httptest.ResponseRecorder {
	p.t.Helper()
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.RemoteAddr = keyGateLoopbackPeer
	r.Host = fmt.Sprintf("localhost:%d", p.server.ActualPort)
	if p.key != "" {
		r.Header.Set("Authorization", "Bearer "+p.key)
	}
	for name, value := range headers {
		r.Header.Set(name, value)
	}
	return serve(p.server, r)
}

// becomes waits until the sign-in with a code is no longer on its way, and returns how it ended.
func (p localPage) becomes() pollResponse {
	p.t.Helper()
	var how pollResponse
	testwait.For(p.t, func() bool {
		how = readAs[pollResponse](p.t, p.send(http.MethodGet, "/api/auth/device/poll", ""), http.StatusOK)
		return how.Status != devicePending
	})
	return how
}

// signIn signs in with a code.
func (p localPage) signIn() {
	p.t.Helper()
	wantResponse(p.t, p.send(http.MethodPost, "/api/auth/device/start", ""), http.StatusOK, "ABCD-EFGH")
	if how := p.becomes(); how.Status != deviceDone {
		p.t.Fatalf("the sign-in ended as %+v", how)
	}
}

// who returns the ID of the person who is signed in, or "".
func (p localPage) who() string {
	p.t.Helper()
	w := p.send(http.MethodGet, "/api/me", "")
	if w.Code == http.StatusNoContent {
		return ""
	}
	return readAs[signedInAccount](p.t, w, http.StatusOK).Sub
}

// openPages starts a server for each port, with a folder of its own, and opens their consoles. The
// computer has a home of its own, in which nobody is signed in.
func openPages(t *testing.T, ports ...int) (*lateretest.Service, []localPage) {
	t.Helper()
	isolateKeyGateEnv(t)
	service := lateretest.NewService(t)
	pages := make([]localPage, len(ports))
	for i, port := range ports {
		sc, configDir := runServerOn(t, port, "AUTH_URL="+service.URL+"\n")
		pages[i] = localPage{t, sc, ReadServerAPIKey(configDir)}
	}
	return service, pages
}

// signInFile is where this computer has its sign-in.
func signInFile(t *testing.T) string {
	t.Helper()
	file, err := login.Path(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	return file
}

// The sign-in is of the computer: two servers and the latere command have the same one, whichever
// of them somebody has used for it.
func TestSignIn_IsOneForTheComputer(t *testing.T) {
	service, pages := openPages(t, 0, 0)
	service.SignInAs("ada")
	pages[0].signIn()
	wantResponse(t, pages[1].send(http.MethodGet, "/api/me", ""), http.StatusOK,
		`{"sub":"ada","email":"ada@example.com","name":"Ada","avatar_url":"","initials":"AD"}`)
	var saved struct {
		ClientID     string `json:"client_id"`
		RefreshToken string `json:"refresh_token"`
	}
	content, err := os.ReadFile(signInFile(t))
	if err := errors.Join(err, json.Unmarshal(content, &saved, jsonopt.Read)); err != nil {
		t.Fatal(err)
	}
	if saved.ClientID != login.Client || !service.Holds(saved.RefreshToken) {
		t.Errorf("the sign-in is kept as %s", content)
	}

	wantResponse(t, pages[1].send(http.MethodPost, "/logout", ""), http.StatusOK, `{"redirect":"/"}`)
	if who := pages[0].who(); who != "" || service.Holds(saved.RefreshToken) {
		t.Errorf("after the sign-out %q is signed in, and the service takes the sign-in: %v", who, service.Holds(saved.RefreshToken))
	}

	service.SignInAs("grace")
	refresh := service.SaveSignIn(signInFile(t), "latere-cli")
	for i, page := range pages {
		if got := page.who(); got != "grace" {
			t.Errorf("server %d has %q signed in, want the person of the latere command", i+1, got)
		}
	}
	w := pages[0].send(http.MethodGet, "/login", "")
	if at := w.Header().Get("Location"); w.Code != http.StatusFound || at != "/" {
		t.Errorf("somebody who is signed in is sent to %q with %d", at, w.Code)
	}
	wantResponse(t, pages[0].send(http.MethodPost, "/logout", ""), http.StatusOK, "redirect")
	if _, err := os.Stat(signInFile(t)); !errors.Is(err, fs.ErrNotExist) || service.Holds(refresh) {
		t.Errorf("the latere command is still signed in: %v", err)
	}
}

func TestSignIn_WithACode(t *testing.T) {
	service, pages := openPages(t, 0)
	page := pages[0]
	poll := func(want deviceStatus, says string) {
		t.Helper()
		if how := page.becomes(); how.Status != want || !strings.Contains(how.Error, says) {
			t.Errorf("the sign-in is %+v, want it %s", how, want)
		}
	}
	poll(deviceIdle, "")

	service.AnswerCodes("authorization_pending")
	started := readAs[startResponse](t, page.send(http.MethodPost, "/api/auth/device/start", ""), http.StatusOK)
	if started.UserCode != "ABCD-EFGH" || started.VerificationURI == "" || started.ExpiresIn < 30 {
		t.Errorf("the code is %+v", started)
	}
	wantResponse(t, page.send(http.MethodGet, "/api/auth/device/poll", ""), http.StatusOK, `"status":"pending"`)
	wantResponse(t, page.send(http.MethodPost, "/api/auth/device/cancel", ""), http.StatusNoContent, "")
	poll(deviceIdle, "")

	for answer, want := range map[string]pollResponse{
		"access_denied": {deviceDenied, "denied"}, "expired_token": {deviceExpired, "expired"}, "invalid_grant": {deviceFailed, "failed"},
	} {
		service.AnswerCodes(answer)
		wantResponse(t, page.send(http.MethodPost, "/api/auth/device/start", ""), http.StatusOK, "ABCD-EFGH")
		poll(want.Status, want.Error)
	}
	if who := page.who(); who != "" {
		t.Errorf("%q is signed in without a confirmation", who)
	}

	service.GoAway(true)
	wantResponse(t, page.send(http.MethodPost, "/api/auth/device/start", ""), http.StatusBadGateway, "sign_in_code_not_given")
	poll(deviceIdle, "")
}

// The sign-in of this computer is at another service, which is not lost by accident.
func TestSignIn_AtAnotherService(t *testing.T) {
	service, pages := openPages(t, 0)
	other := lateretest.NewService(t)
	refresh := other.SaveSignIn(signInFile(t), "latere-cli")
	if who := pages[0].who(); who != "" {
		t.Errorf("%q is signed in at another service", who)
	}
	wantResponse(t, pages[0].send(http.MethodPost, "/api/auth/device/start", ""), http.StatusOK, "ABCD-EFGH")
	if how := pages[0].becomes(); how.Status != deviceFailed || how.Error != failSignInElsewhere.Message() {
		t.Errorf("the sign-in ended as %+v", how)
	}
	wantResponse(t, pages[0].send(http.MethodPost, "/logout", ""), http.StatusConflict, "sign_in_elsewhere")
	if !other.Holds(refresh) || len(service.Asked("/revoke")) > 0 {
		t.Error("the sign-in at the other service is over")
	}
}

// Where a program gets no code, the browser goes to the page of the service and comes back.
func TestSignIn_ByRedirect(t *testing.T) {
	port := freePort(t)
	service, pages := openPages(t, port)
	page := pages[0]
	if page.server.ActualPort != port {
		t.Skipf("another program has taken port %d meanwhile", port)
	}
	service.RefuseCodes()
	service.SignInAs("ada")
	wantResponse(t, page.send(http.MethodPost, "/api/auth/device/start", ""), http.StatusConflict, "sign_in_code_unavailable")
	remote := keyGateRequest(t, "/api/auth/device/start", keyGateRemotePeer, page.key)
	remote.Method = http.MethodPost
	wantResponse(t, serve(page.server, remote), http.StatusConflict, "sign_in_at_computer")

	// Nobody else can begin or end it: that would sign this computer in with an account of theirs.
	for _, target := range []string{"/login", "/callback?code=c&state=s"} {
		if w := serve(page.server, keyGateRequest(t, target, keyGateRemotePeer, "")); w.Code != http.StatusUnauthorized {
			t.Errorf("GET %s from another computer: status = %d, want 401", target, w.Code)
		}
	}

	// A browser that opens an address has no key.
	browser := localPage{t, page.server, ""}
	begun := browser.send(http.MethodGet, "/login", "")
	if begun.Code != http.StatusFound || !strings.HasPrefix(begun.Header().Get("Location"), service.URL+"/authorize?") {
		t.Fatalf("GET /login = %d to %q", begun.Code, begun.Header().Get("Location"))
	}
	stay := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	there, err := stay.Get(begun.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	_ = there.Body.Close()
	back, err := there.Location()
	if err != nil || back.Port() != fmt.Sprint(port) {
		t.Fatalf("the service sends the browser to %v, %v", back, err)
	}
	var cookies []string
	for _, c := range begun.Result().Cookies() {
		cookies = append(cookies, c.Name+"="+c.Value)
	}
	w := browser.sendWith(http.MethodGet, back.RequestURI(), "", map[string]string{"Cookie": strings.Join(cookies, "; ")})
	if at := w.Header().Get("Location"); w.Code != http.StatusFound || at != "/" {
		t.Errorf("GET /callback = %d to %q, want the start page", w.Code, at)
	}
	for _, c := range w.Result().Cookies() {
		if c.MaxAge >= 0 {
			t.Errorf("the browser gets the cookie %s", c.Name)
		}
	}
	if who := page.who(); who != "ada" {
		t.Errorf("%q is signed in, want ada", who)
	}
	// Signing out ends there as well, and brings the browser back.
	out := readAs[signedOut](t, page.send(http.MethodPost, "/logout", ""), http.StatusOK)
	if !strings.HasPrefix(out.Redirect, service.URL+"/logout?post_logout_redirect_uri=") {
		t.Errorf("the browser signs out at %q", out.Redirect)
	}
}

// freePort returns a port that was free a moment ago.
func freePort(t *testing.T) (port int) {
	t.Run("port", func(t *testing.T) { port = occupyPort(t) })
	return port
}

// The service sends a browser back to one address. When that leads to another program, the code
// would reach that one, so the browser is not sent there at all.
func TestSignIn_RedirectToAnotherProgram(t *testing.T) {
	isolateKeyGateEnv(t)
	service := lateretest.NewService(t)
	occupied := occupyPort(t)
	for _, tt := range []struct {
		name, env string
		port      int
		redirect  bool
	}{
		{"the port is taken", "AUTH_URL=" + service.URL, occupied, false},
		{"the port is another one than Latere knows", "", 0, false},
		{"an address is configured", "AUTH_URL=" + service.URL + "\nAUTH_REDIRECT_URL=https://wf.example.test/callback", occupied, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sc, configDir := runServerOn(t, tt.port, tt.env+"\n")
			page := localPage{t, sc, ReadServerAPIKey(configDir)}
			config := readAs[struct {
				Offered    bool `json:"auth_enabled"`
				ByRedirect bool `json:"auth_redirect_enabled"`
			}](t, page.send(http.MethodGet, "/api/config", ""), http.StatusOK)
			if !config.Offered || config.ByRedirect != tt.redirect {
				t.Errorf("the console hears %+v", config)
			}
			w := page.send(http.MethodGet, "/login", "")
			if tt.redirect {
				if at := w.Header().Get("Location"); !strings.Contains(at, "redirect_uri="+url.QueryEscape("https://wf.example.test/callback")) {
					t.Errorf("the browser is sent to %q", at)
				}
				return
			}
			failed := readAs[httpjson.ErrorEnvelope](t, w, http.StatusServiceUnavailable).Error
			if failed.Code != "redirect_sign_in_unavailable" || failed.Message == "" || failed.Details["bound_port"] != float64(sc.ActualPort) || w.Header().Get("Location") != "" {
				t.Errorf("GET /login fails with %+v", failed)
			}
		})
	}
}

func TestStrayRedirect(t *testing.T) {
	here := account{redirectURL: "http://localhost:9000/callback", ownRedirect: true}
	if why := strayRedirect(here, "127.0.0.1:9000", 9000); why != nil {
		t.Errorf("at another service: %v", why)
	}
	here.registered = true
	if why := strayRedirect(here, "127.0.0.1:9000", 9000); why == nil {
		t.Error("a browser comes back from Latere to a port that is not registered there")
	}
	here.redirectURL = "http://localhost:8080/callback"
	if why := strayRedirect(here, ":8080", 8080); why != nil {
		t.Errorf("on the port that Latere knows: %v", why)
	}
}

// The page in the console has the same sentence as the answer, in each of its languages, and it
// has no address in it.
func TestSignIn_SentenceWithoutARedirect(t *testing.T) {
	says := failRedirectSignInOff.Message()
	for _, tell := range []string{"localhost", "://", "/login", "/callback", "8080"} {
		if strings.Contains(says, tell) {
			t.Errorf("the sentence %q has %q", says, tell)
		}
	}
	texts, err := os.ReadFile(filepath.Join("..", "..", "frontend", "src", "i18n", "zh", "shell.ts"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(texts), says) {
		t.Errorf("the console does not have %q in Chinese", says)
	}
}

// Signing out signs all programs of the computer out. A page of another website cannot do that:
// not with a link and not with a form.
func TestSignOut_OnlyFromTheConsole(t *testing.T) {
	service, pages := openPages(t, 0)
	page, foreign := pages[0], localPage{t, pages[0].server, ""}
	service.SignInAs("ada")
	page.signIn()
	for name, send := range map[string]func() *httptest.ResponseRecorder{
		"a link to the sign-out": func() *httptest.ResponseRecorder {
			return foreign.sendWith(http.MethodGet, "/logout", "", map[string]string{"Referer": "https://evil.example/", "Sec-Fetch-Site": "cross-site", "Sec-Fetch-Mode": "navigate"})
		},
		"a form": func() *httptest.ResponseRecorder {
			return foreign.sendWith(http.MethodPost, "/logout", "", map[string]string{"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site", "Sec-Fetch-Mode": "navigate"})
		},
	} {
		if w := send(); page.who() != "ada" {
			t.Fatalf("%s was answered %d, and nobody is signed in", name, w.Code)
		}
	}
	// Without the service this computer is signed out all the same.
	service.GoAway(true)
	wantResponse(t, page.send(http.MethodPost, "/logout", ""), http.StatusOK, "redirect")
	if who := page.who(); who != "" {
		t.Errorf("%q is signed in", who)
	}
}

// An earlier Wallfacer had the sign-in in a cookie of the browser. That one says nothing any more,
// and the browser is told to forget it.
func TestSignIn_SessionOfABrowser(t *testing.T) {
	isolateKeyGateEnv(t)
	sc, configDir := runServerOn(t, 0, "")
	name := strings.TrimPrefix(earlierSessionCookie(configDir), "__Host-") // which only a page with encryption can have
	w := localPage{t, sc, ReadServerAPIKey(configDir)}.sendWith(http.MethodGet, "/api/me", "", map[string]string{"Cookie": name + "=of-before"})
	if w.Code != http.StatusNoContent {
		t.Errorf("GET /api/me = %d %s, want nobody", w.Code, w.Body)
	}
	forgotten := false
	for _, c := range w.Result().Cookies() {
		forgotten = forgotten || c.Name == name && c.MaxAge < 0
	}
	if !forgotten {
		t.Errorf("the browser keeps %s: %v", name, w.Header().Values("Set-Cookie"))
	}
}

// What a person does here is in their name, also with a request that has only the key.
func TestSignIn_NamesWhoDidIt(t *testing.T) {
	isolateKeyGateEnv(t)
	service := lateretest.NewService(t)
	s := newWorkspaceServer(t)
	s.env = "AUTH_URL=" + service.URL
	s.add(workspacetest.ID, "backlog")
	s.start()
	creator := func() string {
		t.Helper()
		return readAs[struct {
			CreatedBy string `json:"created_by"`
		}](t, s.send(http.MethodPost, workspacetest.Address+"/tasks", `{"prompt":"build it"}`), http.StatusCreated).CreatedBy
	}
	if who := creator(); who != "" {
		t.Errorf("the task is of %q, and nobody is signed in", who)
	}
	service.SignInAs("ada")
	service.SaveSignIn(signInFile(t), "latere-cli")
	if who := creator(); who != "ada" {
		t.Errorf("the task is of %q, want ada", who)
	}
}

// A server that has no place for a sign-in says so where one is asked for, and nowhere else.
func TestAccount_WithoutAPlace(t *testing.T) {
	a := &accountRoutes{}
	wantResponse(t, callRoute(t, a.AuthMe, http.MethodGet, "/api/me", ""), http.StatusNoContent, "")
	wantResponse(t, callRoute(t, a.Logout, http.MethodPost, "/logout", ""), http.StatusOK, `{"redirect":"/"}`)
	for _, serve := range []http.HandlerFunc{a.Login, a.Callback, a.AuthDeviceStart} {
		wantResponse(t, callRoute(t, serve, http.MethodGet, "/", ""), http.StatusServiceUnavailable, "sign_in_unavailable")
	}
	e := edgeOver(t, t.TempDir())
	config := func() string {
		return callRoute(t, routes(e).ServeHTTP, http.MethodGet, "/api/config", "").Body.String()
	}
	if got := config(); !strings.Contains(got, `"auth_enabled":false`) || strings.Contains(got, "auth_url") {
		t.Errorf("the console hears %s", got)
	}
}
