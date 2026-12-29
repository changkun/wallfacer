// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/edge/edgetest"
	"latere.ai/x/wallfacer/internal/pkg/shell"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// inTerminal returns the words that a shell makes of a command.
func inTerminal(t *testing.T, command string) []string {
	t.Helper()
	out, err := shell.Run(t.Context(), t.TempDir(), `printf '%s\n' `+command)
	if err != nil {
		t.Fatalf("%s: %v", command, err)
	}
	return strings.Split(out, "\n")
}

type backupAnswer struct {
	Making  bool
	Last    *struct{ File string }
	Restore string
}

// A person takes the command from the settings into another terminal. It is that of the
// Wallfacer they look at, and the one in their home folder stays as it is.
func TestCommand_RestoreThatTheConsoleShows(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a process cannot send itself the signal that stops the server")
	}
	ownSignIn(t)
	parent := t.TempDir()
	mine, elsewhere, saved := filepath.Join(parent, "it's a try"), filepath.Join(parent, "tasks"), filepath.Join(parent, "My disk")
	for _, folder := range []string{mine, saved} {
		if err := os.Mkdir(folder, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	workspaces := filepath.Join(mine, "workspaces.json")
	var now backupAnswer
	t.Run("while the server runs", func(t *testing.T) {
		s := startRunWith(t, "", []string{"-home", mine, "-data", elsewhere})
		s.getJSON(t, "/api/backup", &now)
		if want := " restore -home '" + strings.ReplaceAll(mine, "'", `'\''`) + "' -data " + elsewhere + " <file>"; !strings.HasSuffix(now.Restore, want) {
			t.Errorf("before the first backup the command is %q, want it to end in %q", now.Restore, want)
		}
		if resp, body := s.do(t, http.MethodPost, "/api/workspaces", fmt.Sprintf(`{"name":"parser","folders":[%q]}`, t.TempDir())); resp.StatusCode >= 300 {
			t.Fatalf("make a workspace: %d %s", resp.StatusCode, body)
		}
		if resp, body := s.do(t, http.MethodPatch, "/api/backup", fmt.Sprintf(`{"folder":%q}`, saved)); resp.StatusCode != http.StatusOK {
			t.Fatalf("choose a folder: %d %s", resp.StatusCode, body)
		}
		s.do(t, http.MethodPost, "/api/backup", "")
		waittest.For(t, testwait.Limit, func() bool {
			s.getJSON(t, "/api/backup", &now)
			return !now.Making && now.Last != nil
		})
	})
	if err := os.WriteFile(workspaces, []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Another terminal, in which the variables name something else.
	terminal := t.TempDir()
	others := []string{"HOME=" + terminal, "WALLFACER_HOME=" + terminal, "DATA_DIR=" + filepath.Join(terminal, "d"), "ENV_FILE=" + filepath.Join(terminal, "e")}
	if code, out := runCommand(t, terminal, others, inTerminal(t, now.Restore)[1:]...); code != 0 {
		t.Fatalf("%s: %d %s", now.Restore, code, out)
	}
	if back, err := os.ReadFile(workspaces); err != nil || !strings.Contains(string(back), `"parser"`) {
		t.Errorf("after the command the workspaces are %s, %v", back, err)
	}
	if left, err := os.ReadDir(terminal); err != nil || len(left) > 0 {
		t.Errorf("the folder of the terminal has %v (%v), want nothing", left, err)
	}
}

// The usual Wallfacer needs no flag, and the command is one to remember.
func TestCommand_RestoreOfTheUsualOne(t *testing.T) {
	ownSignIn(t)
	t.Setenv("WALLFACER_HOME", "")
	usual := ConfigDir()
	other := filepath.Join(filepath.Dir(usual), "d")
	for name, tt := range map[string]struct {
		dataDir string
		args    []string
		flags   string
	}{
		"as it is": {flags: ""},
		// A command without a flag would work on what the variable names.
		"beside a variable that names another place": {dataDir: other, args: []string{"-home", usual}, flags: " -home " + usual},
		"with its tasks elsewhere":                   {dataDir: other, flags: " -home " + usual + " -data " + other},
	} {
		t.Run(name, func(t *testing.T) {
			var now backupAnswer
			s := startRunWith(t, tt.dataDir, tt.args)
			s.getJSON(t, "/api/backup", &now)
			program, rest, _ := strings.Cut(now.Restore, " restore")
			if want := tt.flags + " <file>"; rest != want || !filepath.IsAbs(strings.Trim(program, `"'`)) {
				t.Errorf("the command is %q, want the whole path of this program and %q", now.Restore, want)
			}
		})
	}
}

// startRunWith starts `wallfacer run` with more flags, in the folder that they name or in
// .wallfacer of the home folder.
func startRunWith(t *testing.T, dataDir string, args []string) *liveServer {
	t.Helper()
	t.Setenv("DATA_DIR", dataDir)
	t.Setenv("ENV_FILE", "")
	t.Setenv("WALLFACER_HOME", "")
	config := ConfigDir()
	if i := slices.Index(args, "-home"); i >= 0 {
		config = args[i+1]
	}
	if err := os.MkdirAll(config, 0o755); err != nil {
		t.Fatal(err)
	}
	env := filepath.Join(config, ".env")
	if err := os.WriteFile(env, []byte("WALLFACER_HOST_CLAUDE_BINARY="+env+"\nWALLFACER_SERVER_API_KEY=key-1\nAUTH_URL=http://127.0.0.1:1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := startCommand(t, func(addr string) {
		RunServer(ConfigDir(), append([]string{"-no-browser", "-addr", addr}, args...), edgetest.Console(), edgetest.Docs())
	})
	s.key = "key-1"
	return s
}

// Who wants to use their phone gets the command that starts this server again, on its port and
// with what else it was started with.
func TestCommand_RunForOtherDevices(t *testing.T) {
	ownSignIn(t)
	mine := t.TempDir()
	s := startRunWith(t, "", []string{"-home", mine, "-log-format", "json"})
	var now struct{ Command string }
	s.getJSON(t, "/api/devices", &now)
	at, err := url.Parse(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	if want := " run -addr :" + at.Port() + " -home " + shell.Quoted(mine) + " -log-format=json -no-browser"; !strings.HasSuffix(now.Command, want) {
		t.Errorf("the command is %q, want it to end in %q", now.Command, want)
	}
}
