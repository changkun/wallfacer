// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zalando/go-keyring"
	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/edge/edgetest"
	"latere.ai/x/wallfacer/internal/pkg/folderlock"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/product"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// Whoever has started v0.8.0 with variables starts this one with the same.
func TestCommand_TakesVariablesWithTheirOldNames(t *testing.T) {
	dir := t.TempDir()
	writeSpecFile(t, filepath.Join(dir, "saved.zip"), "")
	writeSpecFile(t, filepath.Join(dir, "config", "server-api-key", "occupied"), "") // which ends the start
	for name, c := range map[string]struct {
		args, env []string
		want      string
	}{
		"a server for a team": {
			args: []string{"web", "backup", "saved.zip"}, env: []string{"WALLFACER_DATABASE_URL=postgres://127.0.0.1:1/none"},
			want: "file already exists", // and not that there is no database
		},
		"its log": {
			args: []string{"web", "-addr", "127.0.0.1:0"}, env: []string{"NEUTRON_URL=", "WALLFACER_SIGNIN=company"},
			want: `"names":"WALLFACER_SIGNIN is NEUTRON_SIGNIN"`,
		},
		"the log of a board": {
			args: []string{"run", "-no-browser", "-addr", "127.0.0.1:0", "-log-format", "json"}, env: []string{"WALLFACER_SERVER_API_KEY=hush", "WALLFACER_MODEL=opus"},
			want: `"names":"WALLFACER_MODEL is NEUTRON_MODEL, WALLFACER_SERVER_API_KEY is NEUTRON_SERVER_API_KEY"`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			code, out := runCommand(t, dir, c.env, c.args...)
			if code != 1 || !strings.Contains(out, c.want) || strings.Contains(out, "hush") {
				t.Errorf("exit code %d, want 1 with %q and no value of a variable; output:\n%s", code, c.want, out)
			}
		})
	}
}

// earlierHome is the home folder of somebody who has used v0.8.0.
type earlierHome struct {
	product.Folders
	folder string // of their workspace
}

const (
	earlierWorkspace = "7c9e6679-7425-40de-944b-e07fc1f90ae7"
	earlierKey       = "0123456789abcdef"
	earlierTask      = "11111111-1111-4111-8111-111111111111"
	earlierRoutine   = "22222222-2222-4222-8222-222222222222"
	earlierIdea      = "33333333-3333-4333-8333-333333333333"
	earlierChat      = "44444444-4444-4444-8444-444444444444"
)

// newEarlierHome makes one as v0.8.0 leaves it: a task that waits, with a worktree in which
// something is staged, one that has not begun, a routine, a chat, and a connection to GitHub in
// the keyring.
func newEarlierHome(t *testing.T) earlierHome {
	t.Helper()
	ownSignIn(t)
	for _, name := range []string{"NEUTRON_HOME", "DATA_DIR", "ENV_FILE", "ADDR", "LOG_FORMAT", "NEUTRON_SERVER_API_KEY", "NEUTRON_COORDINATION_URL", "AUTH_URL", "AUTH_REDIRECT_URL"} {
		t.Setenv(name, "")
	}
	h := earlierHome{Folders: usualFolders(), folder: testrepo.New(t, "app.txt", "app\n")}
	copied := filepath.Join(h.Old, "worktrees", earlierTask, "app")
	if err := cmdexec.Git(h.folder, "worktree", "add", "-q", "-b", "task/11111111", copied).Run(); err != nil {
		t.Fatal(err)
	}
	keyring.MockInit()
	const bundle = "9a7b330a-a736-4a3b-8f0e-6d1b3f0f4c11"
	for name, value := range map[string]string{
		bundle:                                `{"version":1,"values":{}}`,
		filepath.Join(h.Old, "github.secret"): `{"url":"https://github.example","client_id":"of-mine","login":"octo","access_token":"t"}`,
	} {
		if err := keyring.Set("wallfacer", name, value); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().UTC().Format(time.RFC3339) // the files of a task that nobody has looked at for long are put away
	task := func(id, has string) string {
		return fmt.Sprintf(`{"schema_version":2,"id":%q,"prompt":"Do it","position":0,"created_at":%q,"updated_at":%q,%s}`, id, now, now, has)
	}
	for name, content := range map[string]string{
		".env": strings.Join([]string{
			"WALLFACER_SERVER_API_KEY=key-1", "WALLFACER_HOST_CLAUDE_BINARY=" + filepath.Join(h.folder, "app.txt"), "AUTH_URL=http://127.0.0.1:1",
			"WALLFACER_SECRET_STORE=keyring", "WALLFACER_SECRET_BUNDLE=" + bundle, "WALLFACER_COORDINATION=0",
			"WALLFACER_GITHUB_URL=https://github.example", "WALLFACER_GITHUB_CLIENT_ID=of-mine", "WALLFACER_GITHUB_APP=mine", "",
		}, "\n"),
		"workspaces.json": fmt.Sprintf(`[{"id":%q,"name":"App","folders":[%q],"data_key":%q}]`, earlierWorkspace, h.folder, earlierKey),
		"data/" + earlierKey + "/" + earlierTask + "/task.json": task(earlierTask, fmt.Sprintf(
			`"status":"waiting","turns":1,"session_id":"s-1","branch_name":"task/11111111","worktree_paths":{%q:%q}`, h.folder, copied)),
		"data/" + earlierKey + "/" + earlierIdea + "/task.json":    task(earlierIdea, `"status":"backlog"`),
		"data/" + earlierKey + "/" + earlierRoutine + "/task.json": task(earlierRoutine, `"status":"backlog","kind":"routine","routine_interval_seconds":3600`),
		"agent-sessions/" + earlierKey + "/threads.json": fmt.Sprintf(
			`{"version":1,"threads":[{"id":%q,"name":"About the parser","created":"2026-01-02T03:04:05Z","updated":"2026-01-02T03:04:05Z"}]}`, earlierChat),
		"agent-sessions/" + earlierKey + "/threads/" + earlierChat + "/messages.jsonl": `{"role":"user","content":"Hi","timestamp":"2026-01-02T03:04:05Z"}` + "\n",
		"worktrees/" + earlierTask + "/app/staged.txt":                                 "staged\n",
	} {
		path := filepath.Join(h.Old, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := cmdexec.Git(copied, "add", "staged.txt").Run(); err != nil {
		t.Fatal(err)
	}
	return h
}

// run starts `neutron run` as a person does, with more flags.
func (h earlierHome) run(t *testing.T, flags ...string) *liveServer {
	t.Helper()
	s := startCommand(t, func(addr string) {
		Main(slices.Concat([]string{"run", "-no-browser", "-addr", addr}, flags), edgetest.Console(), edgetest.Docs())
	})
	s.key = "key-1"
	return s
}

// hasAll looks at everything that the home folder had.
func (h earlierHome) hasAll(t *testing.T, s *liveServer, config string) {
	t.Helper()
	at := "/api/o/local/w/" + earlierWorkspace
	for path, wants := range map[string][]string{
		at + "/tasks":                          {earlierTask, earlierIdea, filepath.Join(config, "worktrees", earlierTask, "app")},
		at + "/tasks/" + earlierTask + "/diff": {"staged.txt"},
		at + "/routines":                       {earlierRoutine},
		at + "/agent/sessions":                 {"About the parser"},
		"/api/github":                          {`"login":"octo"`},
	} {
		resp, body := s.do(t, http.MethodGet, path, "")
		for _, want := range wants {
			if raw, err := json.Marshal(want, jsonopt.Write); err != nil || resp.StatusCode != http.StatusOK || !strings.Contains(body, strings.Trim(string(raw), `"`)) && !strings.Contains(body, want) {
				t.Errorf("GET %s = %d %s, want it to have %s", path, resp.StatusCode, body, want)
			}
		}
	}
	staged, err := cmdexec.Git(filepath.Join(config, "worktrees", earlierTask, "app"), "status", "--porcelain").Output()
	if err != nil || strings.TrimSpace(staged) != "A  staged.txt" {
		t.Errorf("changed in the copy = %q, %v", staged, err)
	}
}

// is tells whether something is at a path: a folder, a file or nothing.
func is(t *testing.T, path, want string) {
	t.Helper()
	got := "nothing"
	if info, err := os.Lstat(path); err == nil && info.IsDir() {
		got = "a folder"
	} else if err == nil {
		got = "a file"
	}
	if got != want {
		t.Errorf("at %s is %s, want %s", path, got, want)
	}
}

func TestCommand_RunRenamesTheFolder(t *testing.T) {
	for name, data := range map[string]string{"as it is": "", "with its tasks named by a variable": "data"} {
		t.Run(name, func(t *testing.T) {
			h := newEarlierHome(t)
			if data != "" {
				t.Setenv("DATA_DIR", filepath.Join(h.Old, data))
			}
			for _, start := range []string{"the first start", "the next one"} {
				t.Run(start, func(t *testing.T) {
					h.hasAll(t, h.run(t), h.Now)
					is(t, h.Now, "a folder")
					is(t, h.Old, "a file")
				})
			}
		})
	}
}

// Somebody has named the folder, in a script or for a service, and goes on to do so.
func TestCommand_RunLeavesAFolderThatWasNamed(t *testing.T) {
	for name, named := range map[string]func(t *testing.T, h earlierHome) []string{
		"by a flag":     func(_ *testing.T, h earlierHome) []string { return []string{"-home", h.Old} },
		"by a variable": func(t *testing.T, h earlierHome) []string { t.Setenv("NEUTRON_HOME", h.Old); return nil },
	} {
		t.Run(name, func(t *testing.T) {
			h := newEarlierHome(t)
			h.hasAll(t, h.run(t, named(t, h)...), h.Old)
			is(t, h.Now, "nothing")
			is(t, h.Old, "a folder")
		})
	}
}

// Nothing depends on the name. A folder that cannot have the new one is used with the old one,
// and gets the new one when nothing is in the way any more.
func TestCommand_RunWithAFolderThatCannotBeRenamed(t *testing.T) {
	for name, block := range map[string]func(t *testing.T, h earlierHome) (free func()){
		"because another program has the name": func(t *testing.T, h earlierHome) func() {
			writeSpecFile(t, filepath.Join(h.Now, "neutron.conf"), "")
			return func() { _ = os.RemoveAll(h.Now) }
		},
		"because the system refuses it": func(t *testing.T, h earlierHome) func() {
			if err := os.Symlink(t.TempDir(), h.Now); err != nil {
				t.Skip(err)
			}
			return func() { _ = os.Remove(h.Now) }
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := newEarlierHome(t)
			free := block(t, h)
			t.Run("meanwhile", func(t *testing.T) {
				h.hasAll(t, h.run(t), h.Old)
				is(t, h.Old, "a folder")
			})
			free()
			t.Run("afterwards", func(t *testing.T) {
				h.hasAll(t, h.run(t), h.Now)
				is(t, h.Old, "a file")
			})
		})
	}
}

// A server of v0.8.0 holds no lock, and would go on to write to paths that are gone.
func TestCommand_RunBesideAnEarlierServer(t *testing.T) {
	h := newEarlierHome(t)
	writeSpecFile(t, filepath.Join(h.Old, ".env"), "WALLFACER_SERVER_API_KEY=key-1\n") // the other process has no keyring
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/config" || r.Header.Get("Authorization") != "Bearer key-1" {
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer other.Close()
	code, out := runCommand(t, t.TempDir(), []string{"NEUTRON_HOME="}, "run", "-no-browser", "-addr", other.Listener.Addr().String())
	if code != 1 || !strings.Contains(out, "another Neutron uses this folder") {
		t.Errorf("exit code %d, want 1 and the reason:\n%s", code, out)
	}
	is(t, h.Old, "a folder")
	is(t, h.Now, "nothing")
}

// The tasks can be used from another folder, which is not the one that is locked then.
func TestCommand_RunWhileOnlyTheTasksAreInUse(t *testing.T) {
	h := newEarlierHome(t)
	writeSpecFile(t, filepath.Join(h.Old, ".env"), "WALLFACER_SERVER_API_KEY=key-1\n") // the other process has no keyring
	other := t.TempDir()
	writeSpecFile(t, filepath.Join(other, ".env"), "AUTH_URL=http://127.0.0.1:1\nNEUTRON_COORDINATION=0\nNEUTRON_HOST_CLAUDE_BINARY="+filepath.Join(h.folder, "app.txt")+"\n")
	h.run(t, "-home", other, "-data", filepath.Join(h.Old, "data"))
	code, out := runCommand(t, t.TempDir(), []string{"NEUTRON_HOME="}, "run", "-no-browser", "-addr", "127.0.0.1:0")
	if code != 0 || !strings.Contains(out, "Neutron runs with this folder already") {
		t.Errorf("exit code %d, want 0 and where the tasks are open:\n%s", code, out)
	}
	is(t, h.Old, "a folder")
	is(t, h.Now, "nothing")
}

// Two starts at once, as of a login item and a person, are one rename.
func TestCommand_RunWhileAnotherStartRenames(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a folder with a lock in it cannot be renamed there")
	}
	h := newEarlierHome(t)
	lock, err := folderlock.Replace(h.Old)
	if err != nil {
		t.Fatal(err)
	}
	renamed := make(chan error)
	go func() {
		time.Sleep(100 * time.Millisecond) // in which the other one looks for a server
		err := os.Rename(h.Old, h.Now)
		lock.Close()
		renamed <- err
	}()
	s := h.run(t)
	if err := <-renamed; err != nil {
		t.Fatal(err)
	}
	h.hasAll(t, s, h.Now)
	is(t, h.Old, "a file")
}

// What is said about the two places, and which of them a command uses.
func TestCommand_WhichFolderIsUsed(t *testing.T) {
	const now, old = product.Folder, product.OldFolder
	for name, c := range map[string]struct {
		there []string
		uses  string
		says  string
	}{
		"nobody has used Neutron":        {uses: now},
		"the present one":                {there: []string{now + "/.env"}, uses: now},
		"the old one":                    {there: []string{old + "/.env"}, uses: old, says: "[ ] 'neutron run' renames the folder to "},
		"both":                           {there: []string{now + "/.env", old + "/.env"}, uses: now, says: old + " is not used; 'neutron run -home "},
		"one of another program":         {there: []string{now + "/neutron.conf"}, uses: now, says: "[!] "},
		"one of another and the old one": {there: []string{now + "/neutron.conf", old + "/.env"}, uses: old, says: "so the folder keeps its old name"},
	} {
		t.Run(name, func(t *testing.T) {
			ownSignIn(t)
			for _, name := range []string{"NEUTRON_HOME", "DATA_DIR", "ENV_FILE"} {
				t.Setenv(name, "")
			}
			home := filepath.Dir(usualFolders().Now)
			for _, name := range c.there {
				writeSpecFile(t, filepath.Join(home, filepath.FromSlash(name)), "")
			}
			out := captureStdout(func() { RunDoctor(ConfigDir(), nil) })
			if !strings.Contains(out, "Config directory:  "+filepath.Join(home, c.uses)+"\n") || !strings.Contains(out, c.says) {
				t.Errorf("want %s to be used and %q to be said:\n%s", c.uses, c.says, out)
			}
			if c.says == "" && (strings.Contains(out, "renames") || strings.Contains(out, "not used")) {
				t.Errorf("something is said about a folder:\n%s", out)
			}
		})
	}
}

// What Neutron would write among the files of another program is lost in them.
func TestCommand_LeavesTheFolderOfAnotherProgram(t *testing.T) {
	ownSignIn(t)
	f := usualFolders()
	writeSpecFile(t, filepath.Join(f.Now, "neutron.conf"), "")
	saved := filepath.Join(t.TempDir(), "saved.zip")
	for _, args := range [][]string{
		{"run", "-no-browser", "-addr", "127.0.0.1:0"}, {"backup", saved}, {"restore", saved}, {"auth", "login", "--server", "http://127.0.0.1:1"},
	} {
		code, out := runCommand(t, t.TempDir(), []string{"NEUTRON_HOME=", "DATA_DIR=", "ENV_FILE="}, args...)
		if code != 1 || !strings.Contains(out, "belongs to another program; name a folder for Neutron with -home") {
			t.Errorf("%s: exit code %d, want 1 and what to do:\n%s", args[0], code, out)
		}
	}
	if left, err := os.ReadDir(f.Now); err != nil || len(left) != 1 {
		t.Errorf("the folder has %v, %v", left, err)
	}
}

// Whoever is new finds nothing of the old name.
func TestCommand_RunForSomebodyNew(t *testing.T) {
	h := newEarlierHome(t)
	if err := os.RemoveAll(h.Old); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NEUTRON_HOST_CLAUDE_BINARY", filepath.Join(h.folder, "app.txt"))
	t.Setenv("AUTH_URL", "http://127.0.0.1:1")
	t.Setenv("NEUTRON_COORDINATION", "0")
	for _, start := range []string{"the first start", "the next one"} {
		t.Run(start, func(t *testing.T) {
			h.run(t)
			is(t, h.Now, "a folder")
			is(t, h.Old, "nothing")
		})
	}
}
