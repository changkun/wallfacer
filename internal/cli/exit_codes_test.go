// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"latere.ai/x/pkg/authkit/cli"

	"latere.ai/x/wallfacer/internal/edge/edgetest"
)

// exitArgsVar carries a command line, one argument per line, to the child
// process that TestCommand_ExitHelper runs it in. The child leaves through
// os.Exit, so it keeps its files in its working directory, which the parent
// removes.
const exitArgsVar = "WALLFACER_TEST_COMMAND"

// TestCommand_ExitHelper runs the command line in exitArgsVar and does nothing
// in an ordinary run.
func TestCommand_ExitHelper(_ *testing.T) {
	line := os.Getenv(exitArgsVar)
	if line == "" {
		return
	}
	args := strings.Split(line, "\n")
	switch name, rest := args[0], args[1:]; name {
	case "spec":
		RunSpec("", rest)
	case "auth":
		RunAuth("", rest)
	case "status":
		RunStatus("", rest)
	case "web":
		RunWeb(rest, edgetest.Console())
	case "backup":
		RunBackup("config", rest)
	case "restore":
		RunRestore("config", rest)
	case "run":
		RunServer("config", rest, edgetest.Console(), edgetest.Docs())
	case "run-as-usual":
		RunServer(ConfigDir(), rest, edgetest.Console(), edgetest.Docs())
	}
}

// runCommand runs args in a child process with dir as its working directory
// and returns its exit code and everything it printed.
func runCommand(t *testing.T, dir string, env []string, args ...string) (int, string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if dir, err = filepath.Abs(dir); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestCommand_ExitHelper$", "-test.count=1")
	cmd.Dir = dir
	cmd.Env = append(append(os.Environ(), env...), exitArgsVar+"="+strings.Join(args, "\n"))
	out, err := cmd.CombinedOutput()
	if cmd.ProcessState == nil {
		t.Fatalf("start the command: %v", err)
	}
	return cmd.ProcessState.ExitCode(), string(out)
}

// TestCommand_ExitCodes holds the exit code and the reason a command ends
// with when it cannot do what was asked.
func TestCommand_ExitCodes(t *testing.T) {
	dir := t.TempDir()
	writeSpecFile(t, filepath.Join(dir, "broken", "local", "bad.md"), strings.Replace(validSpec("Bad"), "drafted", "nonsense", 1))
	writeSpecFile(t, filepath.Join(dir, "unparsed", "local", "bad.md"), "---\ntitle: [\n---\n")
	writeSpecFile(t, filepath.Join(dir, "specs", "local", "there.md"), validSpec("There"))
	writeSpecFile(t, filepath.Join(dir, "env"), "WALLFACER_HOST_CLAUDE_BINARY="+filepath.Join(dir, "env")+"\n")
	writeSpecFile(t, filepath.Join(dir, "config", "server-api-key", "occupied"), "")
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = occupied.Close() }()

	tests := []struct {
		name string
		args []string
		env  []string
		code int
		want string
	}{
		{name: "spec alone", args: []string{"spec"}, code: 2, want: "Usage: wallfacer spec"},
		{name: "unknown spec command", args: []string{"spec", "fold"}, code: 2, want: `unknown subcommand "fold"`},
		{name: "a spec with an error", args: []string{"spec", "validate", "-specs-dir", "broken"}, code: 1, want: `invalid status "nonsense"`},
		{name: "a spec that does not parse", args: []string{"spec", "validate", "-specs-dir", "unparsed"}, code: 1, want: "specs/local/bad.md"},
		{name: "a spec that does not parse, by name", args: []string{"spec", "validate", "-specs-dir", "unparsed", filepath.Join("unparsed", "local", "bad.md")}, code: 1, want: "specs/local/bad.md"},
		{name: "a specs root that is missing", args: []string{"spec", "validate", "-specs-dir", "spces"}, code: 2, want: "specs directory:"},
		{name: "a spec file that is missing", args: []string{"spec", "validate", "specs/local/tehre.md"}, code: 2, want: "no spec file specs/local/tehre.md"},
		{name: "a specs root that is a file", args: []string{"spec", "validate", "-specs-dir", "specs/local/there.md"}, code: 2, want: "build tree from"},
		{name: "new without a path", args: []string{"spec", "new"}, code: 2, want: "Usage: wallfacer spec new"},
		{name: "new over a file", args: []string{"spec", "new", "specs/local/there.md"}, code: 1, want: "already exists"},
		{name: "new with a bad status", args: []string{"spec", "new", "-status", "nonsense", "specs/local/x.md"}, code: 2, want: "nonsense"},
		{name: "backup into two files", args: []string{"backup", "a.zip", "b.zip"}, code: 2, want: "Usage: wallfacer backup [flags] [file]"},
		{name: "backup over a file", args: []string{"backup", "env"}, code: 1, want: "file already exists"},
		{name: "backup into the folder itself", args: []string{"backup", "config"}, code: 1, want: "the folder is part of what is saved"},
		{name: "restore of nothing", args: []string{"restore"}, code: 2, want: "Usage: wallfacer restore [flags] <file>"},
		{name: "restore of another file", args: []string{"restore", "env"}, code: 1, want: "the file is not a complete backup of Wallfacer"},
		{name: "auth alone", args: []string{"auth"}, code: 2, want: "wallfacer auth login"},
		{name: "unknown auth command", args: []string{"auth", "fold"}, code: 2, want: `unknown command "fold"`},
		{name: "login without a client", args: []string{"auth", "login", "-no-browser", "-client-id="}, code: 1, want: "wallfacer auth login: oidc: missing AuthURL or ClientID"},
		{name: "login for two contexts", args: []string{"auth", "login", "--no-browser", "--auth-url=http://127.0.0.1:1", "--personal", "--org=org-1"}, code: 1, want: "--personal and --org"},
		{name: "web with a command that is none", args: []string{"web", "fold"}, code: 2, want: "wallfacer web backup [file]"},
		{name: "web backup into two files", args: []string{"web", "backup", "a.zip", "b.zip"}, code: 2, want: "Usage: wallfacer web backup [file]"},
		{name: "web backup of nothing", args: []string{"web", "backup"}, env: []string{"WALLFACER_DATABASE_URL="}, code: 1, want: "wallfacer web backup: WALLFACER_DATABASE_URL is not set"},
		{name: "web backup over a file", args: []string{"web", "backup", "env"}, env: []string{"WALLFACER_DATABASE_URL=postgres://127.0.0.1:1/none"}, code: 1, want: "file already exists"},
		{name: "web restore of nothing", args: []string{"web", "restore"}, code: 2, want: "Usage: wallfacer web restore <file>"},
		{name: "web restore of another file", args: []string{"web", "restore", "env"}, env: []string{"WALLFACER_DATABASE_URL=postgres://127.0.0.1:1/none"}, code: 1, want: "the file is not a complete backup of a server"},
		{name: "web on a taken address", args: []string{"web", "-addr", occupied.Addr().String()}, env: []string{"WALLFACERD_ADDR=", "WALLFACER_DATABASE_URL=", "AUTH_CLIENT_ID="}, code: 1, want: "server error"},
		{name: "web with a sign-in that is not set up", args: []string{"web", "-addr", "127.0.0.1:0"}, env: []string{"WALLFACER_URL=", "WALLFACER_SIGNIN=company"}, code: 1, want: "WALLFACER_SIGNIN_COMPANY_ISSUER"},
		{name: "run with a log level that is none", args: []string{"run", "-no-browser", "-addr", "127.0.0.1:0", "-log-level", "loud"}, code: 1, want: "fatal: -log-level is not debug, info, warn or error"},
		{name: "run with a key it cannot keep", args: []string{"run", "-no-browser", "-addr", "127.0.0.1:0", "-env-file", filepath.Join(dir, "env")}, env: []string{"WALLFACER_SERVER_API_KEY="}, code: 1, want: "fatal: server api key: persist server api key"},
		// It ends for the reason of the case before, and not because there is no agent.
		{name: "run without any agent program", args: []string{"run", "-no-browser", "-addr", "127.0.0.1:0", "-env-file", filepath.Join(dir, "none")}, env: []string{"WALLFACER_SERVER_API_KEY="}, code: 1, want: "no agent can work yet"},
		{name: "run without any agent program goes on", args: []string{"run", "-no-browser", "-addr", "127.0.0.1:0", "-env-file", filepath.Join(dir, "none")}, env: []string{"WALLFACER_SERVER_API_KEY="}, code: 1, want: "fatal: server api key: persist server api key"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, out := runCommand(t, dir, tt.env, tt.args...)
			if code != tt.code || !strings.Contains(out, tt.want) {
				t.Errorf("exit code %d, want %d with %q; output:\n%s", code, tt.code, tt.want, out)
			}
		})
	}
}

// TestCommand_WebLogsInOneFormat holds that every line the web server logs is
// a JSON object, the warning that comments are not kept among them.
func TestCommand_WebLogsInOneFormat(t *testing.T) {
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = occupied.Close() }()
	_, out := runCommand(t, t.TempDir(), []string{"WALLFACERD_ADDR=", "WALLFACER_DATABASE_URL=", "AUTH_CLIENT_ID="}, "web", "-addr", occupied.Addr().String())
	if !strings.Contains(out, "in memory") {
		t.Errorf("the log lacks the warning about the comments:\n%s", out)
	}
	for line := range strings.Lines(out) {
		if !strings.HasPrefix(line, "{") {
			t.Errorf("a line of the log is no JSON object: %s", line)
		}
	}
}

// TestCommand_SpecValidateUnreadableFolder holds that a folder of the tree that
// cannot be read ends the run, since the specs in it are not checked.
func TestCommand_SpecValidateUnreadableFolder(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a folder that its owner cannot read")
	}
	dir := t.TempDir()
	writeSpecFile(t, filepath.Join(dir, "specs", "local", "fine.md"), validSpec("Fine"))
	closed := filepath.Join(dir, "specs", "closed")
	if err := os.Mkdir(closed, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(closed) })
	if code, out := runCommand(t, dir, nil, "spec", "validate"); code != 2 || !strings.Contains(out, "permission denied") {
		t.Errorf("exit code %d, want 2 and the reason; output:\n%s", code, out)
	}
}

// TestCommand_AuthExitsOnAnUnreadableSignIn holds that a damaged token file is
// an error to whoami and that logout reports a token it cannot remove.
func TestCommand_AuthExitsOnAnUnreadableSignIn(t *testing.T) {
	path, err := cli.DefaultFileTokenStorePath()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(path) })
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out := runCommand(t, t.TempDir(), nil, "auth", "whoami"); code != 1 || !strings.Contains(out, "wallfacer auth whoami:") || !strings.Contains(out, "parse token") {
		t.Errorf("whoami: exit code %d, want 1 and the parse error; output:\n%s", code, out)
	}

	// A directory with something in it stands where the file should be.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(path, "kept"), 0o700); err != nil {
		t.Fatal(err)
	}
	if code, out := runCommand(t, t.TempDir(), nil, "auth", "logout"); code != 1 || !strings.Contains(out, "wallfacer auth logout:") || strings.Contains(out, "Signed out") {
		t.Errorf("logout: exit code %d, want 1 and no success; output:\n%s", code, out)
	}
}
