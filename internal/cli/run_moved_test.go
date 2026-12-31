// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/edge/edgetest"
	"latere.ai/x/wallfacer/internal/pkg/folderlock"
	"latere.ai/x/wallfacer/internal/running"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// usualFolders returns where the Wallfacer of a person with an empty home folder is, and where it
// was up to version 0.8.
func usualFolders(t *testing.T) (now, was string) {
	t.Helper()
	ownSignIn(t)
	t.Setenv("WALLFACER_HOME", "")
	now = ConfigDir()
	return now, filepath.Join(filepath.Dir(now), ".wallfacer")
}

func isThere(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// TestCommand_RunMovesTheEarlierFolder has a person with a workspace, a task and a sign-in in
// the earlier folder. Commands find it there, a server moves it, and nothing is lost by that.
func TestCommand_RunMovesTheEarlierFolder(t *testing.T) {
	now, was := usualFolders(t)
	if err := os.Mkdir(was, 0o755); err != nil {
		t.Fatal(err)
	}
	service, folder, saved := "AUTH_URL="+newIdentityService(t).URL, t.TempDir(), filepath.Join(t.TempDir(), "saved")
	var in, task string
	var signedIn []*http.Cookie
	t.Run("before", func(t *testing.T) {
		t.Setenv("WALLFACER_HOME", was) // a folder that is named stays where it is
		s := startRun(t, was, edgetest.Docs(), service)
		in = s.createWorkspace(t, folder)
		task = s.createTask(t, in)
		resp, _ := s.do(t, http.MethodGet, "/login", "")
		to, err := url.Parse(resp.Header.Get("Location"))
		if err != nil {
			t.Fatal(err)
		}
		resp, _ = s.withCookies(t, "/callback?"+url.Values{"code": {to.Query().Get("nonce")}, "state": {to.Query().Get("state")}}.Encode(), resp.Cookies())
		signedIn = resp.Cookies()
	})
	if got := ConfigDir(); got != was {
		t.Fatalf("a command looks in %s, want %s", got, was)
	}
	RunBackup(ConfigDir(), []string{saved})
	if isThere(now) || !isThere(saved) {
		t.Fatalf("after a backup: %s is there: %v, and the backup: %v", now, isThere(now), isThere(saved))
	}

	s := startRun(t, ConfigDir(), edgetest.Docs(), service)
	if to, err := os.Readlink(was); err != nil || to != filepath.Base(now) || ConfigDir() != now {
		t.Errorf("the earlier folder leads to %q (%v), and a command looks in %s", to, err, ConfigDir())
	}
	testwait.For(t, func() bool { // the server answers while it still opens its workspaces
		resp, body := s.do(t, http.MethodGet, in+"/tasks", "")
		return resp.StatusCode == http.StatusOK && strings.Contains(body, task)
	})
	var saving backupAnswer
	s.getJSON(t, "/api/backup", &saving)
	if !strings.HasSuffix(saving.Restore, " restore <file>") {
		t.Errorf("the command that restores is %q, want no folder in it", saving.Restore)
	}
	s.key = "" // the session is all that the browser has
	if resp, body := s.withCookies(t, "/api/config", signedIn); resp.StatusCode != http.StatusOK {
		t.Errorf("who was signed in gets %d %s", resp.StatusCode, body)
	}
}

// TestCommand_RunOfANewPerson has nothing to move.
func TestCommand_RunOfANewPerson(t *testing.T) {
	now, was := usualFolders(t)
	if err := os.Mkdir(now, 0o755); err != nil {
		t.Fatal(err)
	}
	startRun(t, now, edgetest.Docs())
	if filepath.Base(now) != ".latere" || !isThere(filepath.Join(now, "format.json")) || isThere(was) {
		t.Errorf("a new person works in %s, and has the earlier folder: %v", now, isThere(was))
	}
}

// TestCommand_RunWhileTheEarlierFolderIsUsed leaves the folder to the server that works in it, and
// shows that one.
func TestCommand_RunWhileTheEarlierFolderIsUsed(t *testing.T) {
	now, was := usualFolders(t)
	if err := os.Mkdir(was, 0o755); err != nil {
		t.Fatal(err)
	}
	first, err := running.Take(filepath.Join(was, "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	lock, err := folderlock.Use(was)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	console, opened := httptest.NewServer(http.NotFoundHandler()), fakeBrowser(t)
	defer console.Close()
	first.AnswersAt(console.URL)

	done := make(chan struct{})
	go func() {
		defer close(done)
		RunServer(ConfigDir(), []string{"-addr", freeAddress(t)}, edgetest.Console(), edgetest.Docs())
	}()
	testwait.Closed(t, done)
	if got, err := os.ReadFile(opened); err != nil || string(got) != console.URL+"\n" {
		t.Errorf("the browser got %q (%v), want the server that runs", got, err)
	}
	if isThere(now) || ConfigDir() != was {
		t.Errorf("%s is there: %v, and a command looks in %s", now, isThere(now), ConfigDir())
	}
}

// TestCommand_RunWhileVersion08Runs starts beside a server that holds no lock and is known by its
// answer alone.
func TestCommand_RunWhileVersion08Runs(t *testing.T) {
	now, was := usualFolders(t) // which the child finds too
	writeSpecFile(t, filepath.Join(was, ".env"), "WALLFACER_PLANNING_WINDOW_DAYS=7\n")
	writeSpecFile(t, filepath.Join(was, "server-api-key"), "of-this-folder")
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer of-this-folder" {
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer other.Close()
	code, out := runCommand(t, t.TempDir(), []string{"DATA_DIR=", "ENV_FILE=", "WALLFACER_SERVER_API_KEY="},
		"run-as-usual", "-no-browser", "-addr", other.Listener.Addr().String())
	if code == 0 {
		t.Error("the start ends as if all was well")
	}
	contains(t, "the output", out, "stays where it is", "another Wallfacer uses this folder")
	if isThere(now) || !isThere(filepath.Join(was, ".env")) {
		t.Error("the folder was moved from under the server")
	}
}
