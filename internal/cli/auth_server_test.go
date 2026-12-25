// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"bufio"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/joining"
	"latere.ai/x/wallfacer/internal/joining/client"
)

// connectPage is the page that `wallfacer auth login --server` shows.
var connectPage = regexp.MustCompile(`https?://\S+/connect\?code=(\S+)`)

// logInAt runs `wallfacer auth login --server` with the settings in dir, and has
// who confirm the code that it shows, in an organization. It returns what the
// command printed.
func logInAt(t *testing.T, dir string, who *visitor, organization string, args ...string) string {
	t.Helper()
	old := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w
	defer func() { os.Stderr = old; _ = r.Close() }()
	go func() {
		RunAuth(dir, append([]string{"login", "--no-browser", "--server", who.web.URL}, args...))
		_ = w.Close()
	}()

	var printed strings.Builder
	for lines := bufio.NewReader(r); ; {
		line, err := lines.ReadString('\n')
		printed.WriteString(line)
		if page := connectPage.FindStringSubmatch(line); page != nil {
			if !strings.HasPrefix(page[0], who.web.URL+"/") {
				t.Errorf("the page is %s, and the server %s", page[0], who.web.URL)
			}
			who.ask(t, http.MethodPost, "/api/connect/"+page[1], `{"organization":"`+organization+`"}`, nil)
		}
		if err == io.EOF {
			return printed.String()
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

func auth(dir string, args ...string) string {
	return captureStderr(func() { RunAuth(dir, args) })
}

func contains(t *testing.T, what, text string, wanted ...string) {
	t.Helper()
	for _, want := range wanted {
		if !strings.Contains(text, want) {
			t.Errorf("%s lacks %q:\n%s", what, want, text)
		}
	}
}

type computer struct{ ID, Name, Organization string }

func (v *visitor) computers(t *testing.T) (list []computer) {
	t.Helper()
	v.ask(t, http.MethodGet, "/api/me/computers", "", &list)
	return list
}

// TestCommand_AuthLoginAtAServer follows a computer from its login at a server
// to the logout: a person confirms the code, the server gives the computer a
// token of its own, and both sides know of it until it leaves.
func TestCommand_AuthLoginAtAServer(t *testing.T) {
	ownSignIn(t)
	web, company := startWebWithSignIn(t, newIdentityService(t))
	ada := arrive(t, web, company, "Ada")
	var team struct{ Slug string }
	ada.ask(t, http.MethodPost, "/api/o", `{"name":"The Team"}`, &team)
	dir := filepath.Join(t.TempDir(), "config") // `wallfacer run` was never started

	printed := logInAt(t, dir, ada, team.Slug, "--name", "laptop")
	contains(t, "login", printed, `as "laptop"`, "Connected to "+web.URL, "Ada", "The Team")
	if list := ada.computers(t); len(list) != 1 || list[0].Name != "laptop" || list[0].Organization != "The Team" {
		t.Errorf("the server has %+v", list)
	}
	token, err := client.In(filepath.Join(dir, ".env")).Token()
	if err != nil || token == "" {
		t.Fatalf("no token is kept: %v", err)
	}
	whoami := auth(dir, "whoami")
	contains(t, "whoami", whoami, "Connected to "+web.URL, "Ada", "The Team", "laptop")
	if strings.Contains(printed+whoami, token) {
		t.Errorf("the token was printed:\n%s%s", printed, whoami)
	}

	// It is known by one name at a time.
	logInAt(t, dir, ada, team.Slug, "--name", "desk")
	if list := ada.computers(t); len(list) != 1 || list[0].Name != "desk" {
		t.Errorf("after a second login the server has %+v", list)
	}

	contains(t, "logout", auth(dir, "logout", "--server"), "Disconnected from "+web.URL)
	if list := ada.computers(t); len(list) != 0 {
		t.Errorf("after the logout the server has %+v", list)
	}
	contains(t, "whoami after the logout", auth(dir, "whoami"), "not signed in")
	contains(t, "a second logout", auth(dir, "logout", "--server"), "not connected")
}

// TestCommand_AuthWhenTheServerForgot holds what the commands say when the
// computer was disconnected at the server, and when the server is away.
func TestCommand_AuthWhenTheServerForgot(t *testing.T) {
	store := ownSignIn(t)
	web, company := startWebWithSignIn(t, newIdentityService(t))
	ada := arrive(t, web, company, "Ada")
	dir := t.TempDir()
	logInAt(t, dir, ada, "ada")
	ada.ask(t, http.MethodDelete, "/api/me/computers/"+ada.computers(t)[0].ID, "", nil)
	contains(t, "whoami", auth(dir, "whoami"), "No longer connected to "+web.URL, "wallfacer auth login --server "+web.URL)

	kept := client.In(filepath.Join(dir, ".env"))
	if err := kept.Save(client.Membership{Server: "http://127.0.0.1:1"}, "t-1"); err != nil {
		t.Fatal(err)
	}
	contains(t, "whoami", auth(dir, "whoami"), "Connected to http://127.0.0.1:1", "not known", "does not answer")
	contains(t, "logout", auth(dir, "logout"), "could not be told", "under Account", "Disconnected from http://127.0.0.1:1", "Signed out.")
	if _, joined, err := kept.Membership(); joined || err != nil {
		t.Errorf("the computer still holds on to the server: %v", err)
	}
	contains(t, "whoami", auth(dir, "whoami"), "not signed in", store.Path)
}

// What a server says is shown as text. It cannot steer the terminal.
func TestCommand_AuthPrintsNoTerminalCodes(t *testing.T) {
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `{"error":{"code":"no","message":"\u001b[2JNo entry."}}`)
	}))
	defer bad.Close()
	code, out := runCommand(t, t.TempDir(), []string{"ENV_FILE="}, "auth", "login", "--no-browser", "--server", bad.URL)
	if code != 1 || !strings.Contains(out, "No entry.") || strings.Contains(out, "\x1b") {
		t.Errorf("exit code %d, output %q", code, out)
	}

	ownSignIn(t)
	dir := t.TempDir()
	m := client.Membership{Server: client.Server(bad.URL), Account: joining.Account{Person: "Ada\x1b]0;x\x07", Organization: "Acme"}}
	if err := client.In(filepath.Join(dir, ".env")).Save(m, "t-1"); err != nil {
		t.Fatal(err)
	}
	if said := auth(dir, "whoami"); !strings.Contains(said, "Ada") || strings.ContainsAny(said, "\x1b\x07") {
		t.Errorf("whoami says %q", said)
	}
}

// TestCommand_AuthLoginAtAServerWithoutASignIn holds what a person reads who
// logs in at a server that is not one, or not set up.
func TestCommand_AuthLoginAtAServerWithoutASignIn(t *testing.T) {
	web := startWeb(t, newIdentityService(t), "")
	for address, want := range map[string]string{
		web.URL:              "WALLFACER_SIGNIN",
		"http://127.0.0.1:1": "http://127.0.0.1:1 does not answer",
		"example.com":        "such as https://wallfacer.example.com",
	} {
		code, out := runCommand(t, t.TempDir(), []string{"ENV_FILE="}, "auth", "login", "--no-browser", "--server", address)
		if code != 1 || !strings.Contains(out, "wallfacer auth login: ") || !strings.Contains(out, want) {
			t.Errorf("%s: exit code %d, want 1 and %q; output:\n%s", address, code, want, out)
		}
	}
}
