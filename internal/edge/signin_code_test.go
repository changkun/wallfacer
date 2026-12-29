// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"encoding/base64"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/oteltest"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/product"
)

// codeService is a sign-in service at which each code is confirmed at once, by
// the person that confirmAs names. The token is for the organization that the code
// was asked for.
type codeService struct {
	mu     sync.Mutex
	person string
	asked  url.Values // of the last request for a code
}

// confirmAs names who confirms the codes from now on.
func (s *codeService) confirmAs(person string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.person = person
}

// lastAsked returns what the last code was asked for with.
func (s *codeService) lastAsked() url.Values {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.asked
}

func (s *codeService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch r.URL.Path {
	case "/device/code":
		_ = r.ParseForm()
		s.asked = r.PostForm
		_, _ = fmt.Fprint(w, `{"device_code":"dc","user_code":"UC-1234","verification_uri":"https://verify.example/","expires_in":300,"interval":1}`)
	case "/token":
		claims := fmt.Sprintf(`{"sub":%q,"org_id":%q,"exp":%d}`, s.person, s.asked.Get("org_id"), time.Now().Add(time.Hour).Unix())
		token := "e30." + base64.RawURLEncoding.EncodeToString([]byte(claims)) + ".sig"
		_, _ = fmt.Fprintf(w, `{"access_token":%q,"token_type":"Bearer","expires_in":3600,"refresh_token":"rt"}`, token)
	case "/me/orgs":
		_, _ = fmt.Fprint(w, `[{"id":"org-a","name":"Alice Inc"}]`)
	default:
		_, _ = fmt.Fprint(w, `{}`)
	}
}

// localPage is the console of a server, open in a browser on the same computer.
type localPage struct {
	t      *testing.T
	server *ServerComponents
	key    string
	jar    http.CookieJar
}

func (p localPage) send(method, target, body string) *httptest.ResponseRecorder {
	p.t.Helper()
	return p.sendWith(method, target, body, nil)
}

// sendWith is send with more headers, as the browser adds them. Without the key it is what
// another page can send.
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
	at := &url.URL{Scheme: "http", Host: r.Host, Path: "/"}
	for _, c := range p.jar.Cookies(at) {
		r.AddCookie(c)
	}
	w := serve(p.server, r)
	p.jar.SetCookies(at, w.Result().Cookies())
	return w
}

// signIn signs in with a code, which body asks for.
func (p localPage) signIn(body string) {
	p.t.Helper()
	wantResponse(p.t, p.send(http.MethodPost, "/api/auth/device/start", body), http.StatusOK, "UC-1234")
	waittest.For(p.t, 30*time.Second, func() bool {
		var how pollResponse
		if err := json.UnmarshalRead(p.send(http.MethodGet, "/api/auth/device/poll", "").Body, &how, jsonopt.Read); err != nil {
			p.t.Fatal(err)
		}
		if how.Status != devicePending && how.Status != deviceDone {
			p.t.Fatalf("the sign-in ended as %q: %s", how.Status, how.Error)
		}
		return how.Status == deviceDone
	})
}

// who returns the person who is signed in and their organization.
func (p localPage) who() (person, organization string) {
	p.t.Helper()
	w := p.send(http.MethodGet, "/api/me", "")
	if w.Code != http.StatusOK {
		p.t.Fatalf("GET /api/me = %d %s, want somebody signed in", w.Code, w.Body)
	}
	var me signedInAccount
	if err := json.UnmarshalRead(w.Body, &me, jsonopt.Read); err != nil {
		p.t.Fatal(err)
	}
	return me.Sub, me.OrgID
}

// anotherBrowser returns one without a session, and a sign-in service at address.
func anotherBrowser(t *testing.T) (service *codeService, address string, jar http.CookieJar) {
	t.Helper()
	isolateKeyGateEnv(t)
	service = &codeService{}
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return service, oteltest.NewServer(t, service).URL, jar
}

// openPages starts a server for each port, with a folder of its own, and opens
// their consoles in one browser.
func openPages(t *testing.T, ports ...int) (*codeService, []localPage) {
	t.Helper()
	service, address, jar := anotherBrowser(t)
	pages := make([]localPage, len(ports))
	for i, port := range ports {
		sc, configDir := runServerOn(t, port, "AUTH_URL="+address+"\n")
		pages[i] = localPage{t: t, server: sc, key: ReadServerAPIKey(configDir), jar: jar}
	}
	return service, pages
}

func TestSignIn_TwoServersKeepTheirSessions(t *testing.T) {
	service, pages := openPages(t, 0, 0)
	for i, person := range []string{"ada", "grace"} {
		service.confirmAs(person)
		pages[i].signIn("")
	}
	for i, want := range []string{"ada", "grace"} {
		if got, _ := pages[i].who(); got != want {
			t.Errorf("server %d has %q signed in, want %q", i+1, got, want)
		}
	}
}

// The cookie has the folder of the server in its name, and every browser has that name.
func TestSignIn_StaysWhenTheFolderMoves(t *testing.T) {
	service, address, jar := anotherBrowser(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	service.confirmAs("ada")
	pageOf := func(t *testing.T, name string) localPage {
		folder := filepath.Join(home, name)
		sc := runServerIn(t, folder, 0, "AUTH_URL="+address+"\n")
		return localPage{t: t, server: sc, key: ReadServerAPIKey(folder), jar: jar}
	}
	if err := os.Mkdir(filepath.Join(home, product.OldFolder), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Run("before", func(t *testing.T) { pageOf(t, product.OldFolder).signIn("") })
	if err := os.Rename(filepath.Join(home, product.OldFolder), filepath.Join(home, product.Folder)); err != nil {
		t.Fatal(err)
	}
	t.Run("after", func(t *testing.T) {
		if person, _ := pageOf(t, product.Folder).who(); person != "ada" {
			t.Errorf("%q is signed in, want ada", person)
		}
	})
}

// On a port that was not asked for no redirect comes back, and the code still
// leads to another organization and to the personal account.
func TestSignIn_ChangesTheOrganizationOnAnotherPort(t *testing.T) {
	service, pages := openPages(t, occupyPort(t))
	service.confirmAs("ada")
	page := pages[0]
	page.signIn("")

	for _, step := range []struct{ body, organization string }{
		{`{"org_id":"org-a"}`, "org-a"},
		{`{"personal":true}`, ""},
	} {
		page.signIn(step.body)
		if person, organization := page.who(); person != "ada" || organization != step.organization {
			t.Errorf("after %s the session is of %q for %q, want ada for %q", step.body, person, organization, step.organization)
		}
		if asked := service.lastAsked(); !asked.Has("org_id") || asked.Get("org_id") != step.organization {
			t.Errorf("%s asked the service for a code with %v", step.body, asked)
		}
	}

	wantResponse(t, page.send(http.MethodPost, "/api/auth/device/start", `{"org_id":"org-b"}`), http.StatusForbidden, `"code":"organization_not_member"`)
	if person, _ := page.who(); person != "ada" {
		t.Errorf("a change that was refused left %q signed in", person)
	}
}

// A person whose session has ended signs in for the organization anew.
func TestSignIn_ForAnOrganizationWithoutASession(t *testing.T) {
	service, pages := openPages(t, 0)
	service.confirmAs("ada")
	pages[0].signIn(`{"org_id":"org-a"}`)
	if person, organization := pages[0].who(); person != "ada" || organization != "org-a" {
		t.Errorf("the session is of %q for %q, want ada for org-a", person, organization)
	}
}

// Signing out ends the session and the login of the computer, which the command line uses
// too. A page of another website cannot do that: not with a link, not with a form, and not
// with a link to the address that the sign-in service loads.
func TestSignOut_OnlyFromTheConsoleOrTheSignInService(t *testing.T) {
	service, pages := openPages(t, 0)
	service.confirmAs("ada")
	page, foreign := pages[0], pages[0]
	foreign.key = ""
	tokens := newCoordinationTokenStore()
	signedIn := func() (browser, computer bool) {
		t.Helper()
		token, err := tokens.Load()
		if err != nil {
			t.Fatal(err)
		}
		return page.send(http.MethodGet, "/api/me", "").Code == http.StatusOK, token != nil
	}

	page.signIn("")
	link := map[string]string{"Referer": "https://evil.example/", "Sec-Fetch-Site": "cross-site", "Sec-Fetch-Mode": "navigate", "Sec-Fetch-Dest": "document"}
	form := map[string]string{"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site", "Sec-Fetch-Mode": "navigate", "Sec-Fetch-Dest": "document"}
	for name, send := range map[string]func() *httptest.ResponseRecorder{
		"a link to the sign-out":     func() *httptest.ResponseRecorder { return foreign.sendWith(http.MethodGet, "/logout", "", link) },
		"a form":                     func() *httptest.ResponseRecorder { return foreign.sendWith(http.MethodPost, "/logout", "", form) },
		"a link to the notice of it": func() *httptest.ResponseRecorder { return foreign.sendWith(http.MethodGet, "/logout/notify", "", link) },
	} {
		w := send()
		if browser, computer := signedIn(); !browser || !computer {
			t.Fatalf("%s was answered %d and left the browser signed in: %v, the computer: %v", name, w.Code, browser, computer)
		}
	}

	w := page.send(http.MethodPost, "/logout", "")
	wantResponse(t, w, http.StatusOK, "/logout?post_logout_redirect_uri=")
	if at := w.Header().Get("Location"); at != "" {
		t.Errorf("the answer also redirects to %s", at)
	}
	if browser, computer := signedIn(); browser || computer {
		t.Errorf("after signing out the browser is signed in: %v, the computer: %v", browser, computer)
	}

	page.signIn("")
	wantResponse(t, page.sendWith(http.MethodGet, "/logout/notify", "", map[string]string{"Sec-Fetch-Dest": "iframe"}), http.StatusOK, "")
	if browser, computer := signedIn(); browser || computer {
		t.Errorf("after signing out at the service the browser is signed in: %v, the computer: %v", browser, computer)
	}
}
