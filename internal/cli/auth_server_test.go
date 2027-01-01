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

	"latere.ai/x/wallfacer/internal/auth/latere/lateretest"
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

type signedIn struct{ ID, Name, Organization string }

func (v *visitor) computers(t *testing.T) (list []signedIn) {
	t.Helper()
	v.ask(t, http.MethodGet, "/api/me/computers", "", &list)
	return list
}

// TestCommand_AuthLoginAtAServer follows a computer from its login at a server
// to the logout: a person confirms the code, the server gives the computer a
// token of its own, and both sides know of it until it leaves.
func TestCommand_AuthLoginAtAServer(t *testing.T) {
	ownSignIn(t)
	web, company := startWebWithSignIn(t, lateretest.NewService(t))
	ada := arrive(t, web, company, "Ada")
	var team struct{ Slug string }
	ada.ask(t, http.MethodPost, "/api/o", `{"name":"The Team"}`, &team)
	dir := filepath.Join(t.TempDir(), "config") // `wallfacer run` was never started

	printed := logInAt(t, dir, ada, team.Slug, "--name", "laptop")
	contains(t, "login", printed, `as "laptop"`, "Connected to "+web.URL, "Ada", "The Team")
	if list := ada.computers(t); len(list) != 1 || list[0].Name != "laptop" || list[0].Organization != "The Team" {
		t.Errorf("the server has %+v", list)
	}
	kept := client.In(filepath.Join(dir, ".env"))
	all, err := kept.Memberships()
	if err != nil || len(all) != 1 {
		t.Fatalf("kept is %+v, %v", all, err)
	}
	token, err := kept.Token(all[0])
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
	contains(t, "whoami after the logout", auth(dir, "whoami"), "Not signed in")
	contains(t, "a second logout", auth(dir, "logout", "--server"), "not connected")
}

// TestCommand_AuthAtSeveralServers has one computer in two organizations at one server and in
// a third at another one.
func TestCommand_AuthAtSeveralServers(t *testing.T) {
	ownSignIn(t)
	web, company := startWebWithSignIn(t, lateretest.NewService(t))
	ada := arrive(t, web, company, "Ada")
	var team struct{ Slug string }
	ada.ask(t, http.MethodPost, "/api/o", `{"name":"The Team"}`, &team)
	dir := t.TempDir()
	logInAt(t, dir, ada, team.Slug, "--name", "laptop")
	logInAt(t, dir, ada, "ada", "--name", "laptop")
	elsewhere := client.Membership{Server: "http://127.0.0.1:1", ID: "e-3", Organization: "Guild", OrganizationID: "o-3"}
	if _, err := client.In(filepath.Join(dir, ".env")).Save(t.Context(), elsewhere, "t-3"); err != nil {
		t.Fatal(err)
	}
	if list := ada.computers(t); len(list) != 2 {
		t.Errorf("the server has %+v", list)
	}
	contains(t, "whoami", auth(dir, "whoami"), "organization: The Team", "organization: Ada", "organization: Guild", "not known")

	said := auth(dir, "logout", "--server", web.URL+"/")
	contains(t, "logout from one", said, "Disconnected from "+web.URL+" (The Team).", "Disconnected from "+web.URL+" (Ada).")
	if strings.Contains(said, "Guild") || strings.Contains(said, "Signed out") {
		t.Errorf("more is over than was asked for:\n%s", said)
	}
	if list := ada.computers(t); len(list) != 0 {
		t.Errorf("after the logout the server has %+v", list)
	}
	contains(t, "the same again", auth(dir, "logout", "--server="+web.URL), "not connected to "+web.URL)
	contains(t, "whoami", auth(dir, "whoami"), "organization: Guild")
	for _, args := range [][]string{{"--server", "example.com"}, {web.URL}} {
		code, out := runCommand(t, dir, []string{"ENV_FILE="}, append([]string{"auth", "logout"}, args...)...)
		if code != 1 || !strings.Contains(out, "wallfacer auth logout: ") {
			t.Errorf("%v: exit code %d, output %q", args, code, out)
		}
	}
	contains(t, "logout from all", auth(dir, "logout"), "(Guild)", "Signed out at latere.ai")
	contains(t, "whoami at the end", auth(dir, "whoami"), "Not signed in")
}

// A file that cannot be read is not written over by a login, and the logout takes it away.
func TestCommand_AuthWithABrokenFile(t *testing.T) {
	ownSignIn(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "server.json")
	if err := os.WriteFile(file, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"login", "--no-browser", "--server", "http://127.0.0.1:1"}, {"whoami"}} {
		if code, out := runCommand(t, dir, []string{"ENV_FILE="}, append([]string{"auth"}, args...)...); code != 1 {
			t.Errorf("%v: exit code %d, output %q", args, code, out)
		}
	}
	if code, out := runCommand(t, dir, []string{"ENV_FILE="}, "auth", "logout", "--server"); code != 1 {
		t.Errorf("logout: exit code %d, output %q", code, out)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("the file is still there: %v", err)
	}
}

// TestCommand_AuthWhenTheServerForgot holds what the commands say when the
// computer was disconnected at the server, and when the server is away.
func TestCommand_AuthWhenTheServerForgot(t *testing.T) {
	file := ownSignIn(t)
	web, company := startWebWithSignIn(t, lateretest.NewService(t))
	ada := arrive(t, web, company, "Ada")
	dir := t.TempDir()
	logInAt(t, dir, ada, "ada")
	ada.ask(t, http.MethodDelete, "/api/me/computers/"+ada.computers(t)[0].ID, "", nil)
	contains(t, "whoami", auth(dir, "whoami"), "No longer connected to "+web.URL, "wallfacer auth login --server "+web.URL)

	contains(t, "logout", auth(dir, "logout", "--server"), "Disconnected from "+web.URL) // which is no error

	kept := client.In(filepath.Join(dir, ".env"))
	if _, err := kept.Save(t.Context(), client.Membership{Server: "http://127.0.0.1:1"}, "t-1"); err != nil {
		t.Fatal(err)
	}
	contains(t, "whoami", auth(dir, "whoami"), "Connected to http://127.0.0.1:1", "not known", "does not answer")
	contains(t, "logout", auth(dir, "logout"), "could not be told", "under Account", "Disconnected from http://127.0.0.1:1", "Signed out at latere.ai")
	if all, err := kept.Memberships(); len(all) > 0 || err != nil {
		t.Errorf("the computer still holds on to the server: %v", err)
	}
	contains(t, "whoami", auth(dir, "whoami"), "Not signed in", file)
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
	m := client.Membership{Server: client.Server(bad.URL), Person: "Ada\x1b]0;x\x07", Organization: "Acme"}
	if _, err := client.In(filepath.Join(dir, ".env")).Save(t.Context(), m, "t-1"); err != nil {
		t.Fatal(err)
	}
	if said := auth(dir, "whoami"); !strings.Contains(said, "Ada") || strings.ContainsAny(said, "\x1b\x07") {
		t.Errorf("whoami says %q", said)
	}
}

// TestCommand_AuthLoginAtAServerWithoutASignIn holds what a person reads who
// logs in at a server that is not one, or not set up.
func TestCommand_AuthLoginAtAServerWithoutASignIn(t *testing.T) {
	web := startWeb(t, lateretest.NewService(t), "")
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
