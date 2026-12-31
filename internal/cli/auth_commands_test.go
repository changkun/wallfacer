// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/auth/latere/lateretest"
	"latere.ai/x/wallfacer/internal/auth/latere/login"
)

// ownSignIn gives the test a home of its own, so the sign-in it stores is
// seen by no other test, and returns the file for it. It is a
// folder in the home of the tests: a command that the test starts would make
// another home if it found itself outside of that one, and leave it behind.
func ownSignIn(t *testing.T) (file string) {
	t.Helper()
	all, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	home, err := os.MkdirTemp(all, "own-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(home) }) // it goes with that of the tests at the latest
	for _, k := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(k, home)
	}
	if file, err = login.Path(os.Getenv); err != nil {
		t.Fatal(err)
	}
	return file
}

// atService gives the test a sign-in service that the AUTH_ variables name, and a home of its own.
func atService(t *testing.T) (service *lateretest.Service, file string) {
	t.Helper()
	service, file = lateretest.NewService(t), ownSignIn(t)
	t.Setenv("AUTH_URL", service.URL)
	return service, file
}

// TestCommand_AuthLogin follows a sign-in with a code to the file that the latere command has too.
func TestCommand_AuthLogin(t *testing.T) {
	service, file := atService(t)

	contains(t, "login", auth("", "login", "--no-browser", "--scopes", "openid,profile"),
		"https://sign.in/device?user_code=ABCD-EFGH", "ABCD-EFGH", "Signed in at latere.ai as Ada <ada@example.com>", "latere command")
	asked := service.Asked("/device/code")
	if len(asked) != 1 || asked[0].Get("client_id") != "wallfacer" || asked[0].Get("scope") != "openid profile" {
		t.Errorf("asked for codes with %v", asked)
	}
	saved, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(saved), `"client_id": "wallfacer"`) {
		t.Errorf("the file has %s, %v", saved, err)
	}

	contains(t, "a second login", auth("", "login", "--no-browser"), "Already signed in at latere.ai as Ada")
	if asked := service.Asked("/device/code"); len(asked) != 1 {
		t.Errorf("a second login asks for a code: %v", asked)
	}
}

// One sign-in is for all programs: that of the latere command is the one of wallfacer, and both end
// with it, at the service as well.
func TestCommand_AuthIsTheSignInOfTheLatereCommand(t *testing.T) {
	service, file := atService(t)
	refresh := service.SaveSignIn(file, "latere-cli")

	contains(t, "whoami", auth("", "whoami"), "Signed in at latere.ai as Ada", "principal_id: u-1\n", "org_id:       none (personal)\n")
	contains(t, "login", auth("", "login", "--no-browser"), "Already signed in")
	if _, said := runCommand(t, t.TempDir(), nil, "auth", "logout"); !strings.HasPrefix(said, "Signed out at latere.ai. The latere command is signed out as well.\n") {
		t.Errorf("logout says %q", said) // and nothing of what its libraries log
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) || service.Holds(refresh) {
		t.Errorf("the sign-in is still there (%v), and holds at the service: %v", err, service.Holds(refresh))
	}
	contains(t, "whoami", auth("", "whoami"), "Not signed in", file)
}

// The service is the one that the env file of wallfacer names, as it is for `wallfacer run`.
func TestCommand_AuthAtTheServiceOfTheSettings(t *testing.T) {
	service, dir := lateretest.NewService(t), t.TempDir()
	ownSignIn(t)
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("AUTH_URL="+service.URL+"\nAUTH_CLIENT_ID=ours\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	contains(t, "login", auth(dir, "login", "--no-browser"), "Signed in at latere.ai as Ada")
	if asked := service.Asked("/device/code"); len(asked) != 1 || asked[0].Get("client_id") != "ours" {
		t.Errorf("asked for codes with %v", asked)
	}
	contains(t, "whoami", auth(dir, "whoami"), "Signed in at latere.ai as Ada")
}

// TestCommand_AuthLoginOrganization holds for whom a sign-in is: for the person, unless a flag
// names an organization. A sign-in that is there is replaced only when a flag asks for another.
func TestCommand_AuthLoginOrganization(t *testing.T) {
	service, _ := atService(t)
	for _, step := range []struct {
		flags []string
		says  string
		org   string
	}{
		{nil, "Signed in", "none (personal)"},
		{[]string{"--org=org-1"}, "Signed in", "org-1"},
		{nil, "Already signed in", "org-1"},
		{[]string{"--org=org-1"}, "Already signed in", "org-1"},
		{[]string{"--personal"}, "Signed in", "none (personal)"},
		{[]string{"--org="}, "Already signed in", "none (personal)"},
	} {
		contains(t, "login "+strings.Join(step.flags, " "), auth("", append([]string{"login", "--no-browser"}, step.flags...)...), step.says)
		contains(t, "whoami", auth("", "whoami"), "org_id:       "+step.org+"\n")
	}
	if asked := service.Asked("/device/code"); len(asked) != 3 || asked[0]["org_id"] == nil {
		t.Errorf("asked for codes with %v, want three that each say for whom", asked)
	}
}

// Where the service gives no codes, a browser signs in, and the command is where it comes back to.
func TestCommand_AuthLoginInABrowser(t *testing.T) {
	service, _ := atService(t)
	service.RefuseCodes()
	t.Setenv("AUTH_REDIRECT_URL", "http://"+freeAddress(t)+"/callback")

	command := startLogin(t)
	page := command.waitFor(`http://127\.0\.0\.1:\d+/login`)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	browser := &http.Client{Jar: jar}
	// A page that is opened by its address alone leads to the sign-in as well.
	if text := readPage(t, browser, strings.TrimSuffix(page, "login")); !strings.Contains(text, "You are signed in.") {
		t.Errorf("the browser shows %q", text)
	}
	command.waitFor("Signed in at latere.ai as Ada")
	if err := command.Wait(); err != nil {
		t.Errorf("the command ends with %v", err)
	}
	contains(t, "whoami", auth("", "whoami"), "Signed in at latere.ai as Ada")
}

// What goes wrong in the browser is in the terminal too, and the command ends.
func TestCommand_AuthLoginDeniedInABrowser(t *testing.T) {
	service, file := atService(t)
	service.RefuseCodes()
	t.Setenv("AUTH_REDIRECT_URL", "http://"+freeAddress(t)+"/callback")

	command := startLogin(t)
	page := command.waitFor(`http://127\.0\.0\.1:\d+/login`)
	if text := readPage(t, http.DefaultClient, strings.TrimSuffix(page, "login")+"callback?"+url.Values{"error": {"access_denied"}}.Encode()); !strings.Contains(text, "The sign-in failed.") {
		t.Errorf("the browser shows %q", text)
	}
	command.waitFor("wallfacer auth login: the sign-in failed: access_denied")
	if err := command.Wait(); err == nil {
		t.Error("the command ends as if it had worked")
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("there is a sign-in: %v", err)
	}
}

// Another program at the address to which the browser comes back would get it, and not the command.
func TestCommand_AuthLoginWhereAnotherProgramIs(t *testing.T) {
	service, file := atService(t)
	service.RefuseCodes()
	service.PutIn(lateretest.Organization{ID: "org-1", Name: "Acme"})
	other, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = other.Close() }()
	login := func(says string, flags ...string) {
		t.Helper()
		code, out := runCommand(t, t.TempDir(), []string{"AUTH_REDIRECT_URL=http://" + other.Addr().String() + "/callback"}, append([]string{"auth", "login", "--no-browser"}, flags...)...)
		if code != 1 || !strings.Contains(out, says) {
			t.Errorf("exit code %d, output %s", code, out)
		}
	}
	login("If Wallfacer is running there, sign in on its page.")
	// Its page signs in for the person alone, so for an organization this command is the only way.
	service.SaveSignIn(file, "wallfacer")
	contains(t, "whoami", auth("", "whoami"), "  organizations, for 'wallfacer auth login --org':\n    org-1  Acme\n")
	login("Stop the program that is running there, and run this command again", "--org=org-1")
}

// TestCommand_AuthLoginFails holds what ends a sign-in with a code, and that it is said.
func TestCommand_AuthLoginFails(t *testing.T) {
	service, file := atService(t)
	for answer, want := range map[string]string{"access_denied": "the sign-in was denied", "expired_token": "the code has expired"} {
		service.AnswerCodes(answer)
		if code, out := runCommand(t, t.TempDir(), nil, "auth", "login", "--no-browser"); code != 1 || !strings.Contains(out, "wallfacer auth login: "+want) {
			t.Errorf("%s: exit code %d, output %s", answer, code, out)
		}
	}
	service.AnswerCodes("")
	service.SaveSignIn(file, "latere-cli")
	elsewhere := lateretest.NewService(t)
	for _, command := range []string{"login", "whoami", "logout"} {
		if code, out := runCommand(t, t.TempDir(), []string{"AUTH_URL=" + elsewhere.URL}, "auth", command); code != 1 || !strings.Contains(out, "signed in at another service") || !strings.Contains(out, service.URL) {
			t.Errorf("%s at another service: exit code %d, output %s", command, code, out)
		}
	}
	if asked := elsewhere.Asked("/device/code"); len(asked) != 0 {
		t.Errorf("the other service gave %d codes", len(asked))
	}
}

// TestCommand_AuthWhoami holds what is said about a sign-in that nobody can vouch for now, and
// about one that the service has ended.
func TestCommand_AuthWhoami(t *testing.T) {
	service, file := atService(t)
	service.SaveSignIn(file, "latere-cli")
	service.GoAway(true)
	contains(t, "whoami", auth("", "whoami"), "Signed in at latere.ai as u-1", "Whether that is still so is not known")
	service.GoAway(false)

	service.LetTokensLast(time.Second) // it is renewed at once
	refresh := service.SaveSignIn(file, "latere-cli")
	contains(t, "whoami", auth("", "whoami"), "Signed in at latere.ai as Ada")
	if service.Holds(refresh) {
		t.Error("the sign-in was not renewed")
	}

	saved, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	contains(t, "logout", auth("", "logout"), "Signed out")
	if err := os.WriteFile(file, saved, 0o600); err != nil {
		t.Fatal(err)
	}
	contains(t, "whoami", auth("", "whoami"), "The sign-in at latere.ai has ended; run 'wallfacer auth login'.")
	contains(t, "login", auth("", "login", "--no-browser"), "Signed in at latere.ai as Ada")
}

// loginCommand is `wallfacer auth login` while it waits for the person.
type loginCommand struct {
	*exec.Cmd
	t     *testing.T
	lines *bufio.Scanner
}

func startLogin(t *testing.T) *loginCommand {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithTimeout(t.Context(), time.Minute)
	t.Cleanup(stop)
	c := exec.CommandContext(ctx, exe, "-test.run=^TestCommand_ExitHelper$", "-test.count=1")
	c.Dir, c.Env = t.TempDir(), append(os.Environ(), exitArgsVar+"=auth\nlogin\n--no-browser")
	said, err := c.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	return &loginCommand{Cmd: c, t: t, lines: bufio.NewScanner(said)}
}

// waitFor reads what the command says until there is something like pattern in it, and returns that.
func (c *loginCommand) waitFor(pattern string) string {
	c.t.Helper()
	wanted, said := regexp.MustCompile(pattern), ""
	for c.lines.Scan() {
		if found := wanted.FindString(c.lines.Text()); found != "" {
			return found
		}
		said += c.lines.Text() + "\n"
	}
	c.t.Fatalf("the command has ended without %s; it said:\n%s", pattern, said)
	return ""
}

func readPage(t *testing.T, browser *http.Client, address string) string {
	t.Helper()
	page, err := browser.Get(address)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = page.Body.Close() }()
	text, err := io.ReadAll(page.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

func TestCommand_AuthHelp(t *testing.T) {
	for _, flag := range []string{"-h", "-help", "--help"} {
		out := captureStderr(func() { RunAuth("", []string{flag}) })
		for _, want := range []string{"auth login", "auth logout", "auth whoami", "--no-browser"} {
			if !strings.Contains(out, want) {
				t.Errorf("auth %s lacks %q:\n%s", flag, want, out)
			}
		}
	}
}
