// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package testenv

import (
	"bytes"
	"errors"
	"flag"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/auth/latere/login"
)

// restoreEnvAfter records every variable runIsolated may change so the test
// leaves the process environment as it found it. It also clears
// isolatedHomeVar for the test: TestMain runs this process under RunIsolated,
// and a test of runIsolated stands for a process started outside any isolated
// run, which is the one that makes a home of its own.
func restoreEnvAfter(t *testing.T) {
	t.Helper()
	for _, k := range append([]string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME", "AppData", "LocalAppData", "GORACE", "GIT_CONFIG_NOSYSTEM", "GIT_CONFIG_GLOBAL", "LATERE_AUTH_TOKEN_FILE", "GIT_CONFIG_COUNT", "GIT_CONFIG_KEY_0", "GIT_CONFIG_VALUE_0", "GIT_CONFIG_KEY_1", "GIT_CONFIG_VALUE_1", "PATH"}, goEnvVars...) {
		t.Setenv(k, os.Getenv(k))
	}
	t.Setenv(isolatedHomeVar, "")
	t.Setenv("RUNNER_TEMP", "") // or it decides where the temporary folder is, and not the test
}

func TestRunIsolatedPointsPerUserLocationsIntoATempDir(t *testing.T) {
	restoreEnvAfter(t)
	t.Setenv("LATERE_AUTH_TOKEN_FILE", filepath.Join(t.TempDir(), "of-the-person.json"))
	// Preset Go variables leave go env unrun, so diagnostics stay empty on a
	// PATH without the go command.
	for _, k := range goEnvVars {
		t.Setenv(k, "preset")
	}
	startHome, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("resolve the starting home: %v", err)
	}
	var home, tokenPath string
	var stderr bytes.Buffer
	code := runIsolated(func() int {
		var err error
		if home, err = os.UserHomeDir(); err != nil {
			t.Errorf("resolve the isolated home: %v", err)
			return 0
		}
		if tokenPath, err = login.Path(os.Getenv); err != nil {
			t.Errorf("resolve the token path: %v", err)
			return 0
		}
		for _, resolve := range []func() (string, error){os.UserConfigDir, os.UserCacheDir, stateDir} {
			dir, err := resolve()
			if err != nil || !Within(dir, home) {
				t.Errorf("per-user directory %q (err %v) is not inside the isolated home %s", dir, err, home)
			}
		}
		// Work that git starts by itself would run into the end of the test.
		if out, err := exec.Command("git", "config", "--get", "maintenance.auto").Output(); err != nil || strings.TrimSpace(string(out)) != "false" {
			t.Errorf("maintenance.auto = %q (err %v), want false", out, err)
		}
		return 3
	}, &stderr)

	if code != 3 {
		t.Errorf("exit code = %d, want the run function's 3", code)
	}
	if home == startHome {
		t.Errorf("home stayed at %s inside the run", home)
	}
	if !Within(tokenPath, home) || filepath.Base(tokenPath) != "auth-token.json" {
		t.Errorf("token path %s is not an auth-token.json inside the isolated home %s", tokenPath, home)
	}
	if _, err := os.Stat(home); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("isolated home %s still exists after the run: %v", home, err)
	}
	if stderr.Len() != 0 {
		t.Errorf("unexpected diagnostics: %s", stderr.String())
	}
}

func TestRunIsolatedPinsGoCachesOutsideTheIsolatedHome(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skipf("go command not on PATH: %v", err)
	}
	restoreEnvAfter(t)
	for _, k := range goEnvVars {
		t.Setenv(k, "")
	}
	got := map[string]string{}
	var home string
	var stderr bytes.Buffer
	runIsolated(func() int {
		var err error
		if home, err = os.UserHomeDir(); err != nil {
			t.Errorf("resolve the isolated home: %v", err)
		}
		for _, k := range goEnvVars {
			got[k] = os.Getenv(k)
		}
		return 0
	}, &stderr)
	if stderr.Len() != 0 {
		t.Fatalf("unexpected diagnostics: %s", stderr.String())
	}
	// TestMain already runs this process under RunIsolated, so the home go env
	// resolves against here is the outer isolated one; what the assertion pins
	// is that the values were resolved before the inner isolation moved HOME.
	for _, k := range []string{"GOCACHE", "GOMODCACHE", "GOPATH"} {
		if got[k] == "" || Within(got[k], home) {
			t.Errorf("%s = %q, want a location resolved before isolation, outside the isolated home %s", k, got[k], home)
		}
	}
}

func TestWithin(t *testing.T) {
	sep := string(filepath.Separator)
	cases := []struct {
		path, dir string
		want      bool
	}{
		{sep + "a", sep + "a", true},
		{sep + filepath.Join("a", "b"), sep + "a", true},
		{sep + "ab", sep + "a", false},
		{sep + "b", sep + "a", false},
		{sep + filepath.Join("a", "..b"), sep + "a", true},
	}
	for _, c := range cases {
		if got := Within(c.path, c.dir); got != c.want {
			t.Errorf("Within(%q, %q) = %v, want %v", c.path, c.dir, got, c.want)
		}
	}
}

// TestChildProcessThatExitsLeavesNoHomeBehind re-executes the test binary the
// way a test of a fatal startup path does, with TMPDIR pointed at an empty
// directory, and has the child leave through os.Exit. The child reaches
// RunIsolated through TestMain; a home it made for itself would survive the
// exit, since os.Exit runs no deferred removal.
func TestChildProcessThatExitsLeavesNoHomeBehind(t *testing.T) {
	if os.Getenv("WALLFACER_TESTENV_CHILD_EXIT") == "1" {
		os.Exit(3)
	}
	tmp := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestChildProcessThatExitsLeavesNoHomeBehind$")
	cmd.Env = append(os.Environ(), "WALLFACER_TESTENV_CHILD_EXIT=1", "TMPDIR="+tmp, "TMP="+tmp, "TEMP="+tmp)
	out, err := cmd.CombinedOutput()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 3 {
		t.Fatalf("child: err = %v, want exit status 3; output:\n%s", err, out)
	}
	entries, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		t.Errorf("the child left %s under its TMPDIR", e.Name())
	}
}

// TestRunIsolatedInAnIsolatedProcessKeepsTheHome covers the in-process half of
// the same rule: with the parent's isolation in place, the run sees the
// parent's home, and returning does not remove it.
func TestRunIsolatedInAnIsolatedProcessKeepsTheHome(t *testing.T) {
	outer, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv(isolatedHomeVar); got != outer {
		t.Fatalf("%s = %q under TestMain, want the isolated home %s", isolatedHomeVar, got, outer)
	}
	var inner string
	var stderr bytes.Buffer
	code := runIsolated(func() int {
		inner, _ = os.UserHomeDir()
		return 5
	}, &stderr)
	if code != 5 {
		t.Errorf("exit code = %d, want the run function's 5", code)
	}
	if inner != outer {
		t.Errorf("home inside the run = %s, want the inherited %s", inner, outer)
	}
	if _, err := os.Stat(outer); err != nil {
		t.Errorf("the inherited home is gone after the run: %v", err)
	}
	if stderr.Len() != 0 {
		t.Errorf("unexpected diagnostics: %s", stderr.String())
	}
}

// TestRunIsolatedDoesNotTrustAStaleMarker sets isolatedHomeVar while HOME
// points somewhere else, as a value exported in a shell would be. The run
// must get a home of its own, not the directory HOME names.
func TestRunIsolatedDoesNotTrustAStaleMarker(t *testing.T) {
	restoreEnvAfter(t)
	for _, k := range goEnvVars {
		t.Setenv(k, "preset")
	}
	elsewhere := t.TempDir()
	t.Setenv("HOME", elsewhere)
	t.Setenv("USERPROFILE", elsewhere)
	t.Setenv(isolatedHomeVar, t.TempDir())
	var home string
	var stderr bytes.Buffer
	runIsolated(func() int {
		home, _ = os.UserHomeDir()
		return 0
	}, &stderr)
	if home == "" || home == elsewhere {
		t.Errorf("home inside the run = %q, want a fresh isolated home, not the one HOME named", home)
	}
	if _, err := os.Stat(home); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("isolated home %s still exists after the run: %v", home, err)
	}
}

func TestForgetOpenedFiles(t *testing.T) {
	record := flag.Lookup("test.testlogfile")
	was := record.Value.String()
	t.Cleanup(func() { _ = record.Value.Set(was) })
	if err := record.Value.Set(filepath.Join(t.TempDir(), "log")); err != nil {
		t.Fatal(err)
	}
	forgetOpenedFiles()
	if now := record.Value.String(); now != "" {
		t.Errorf("the files are still recorded, in %s", now)
	}
}

// The tests run the same on every computer, whatever git is told there.
func TestRunIsolatedReadsNoGitSettingsOfTheComputer(t *testing.T) {
	restoreEnvAfter(t)
	presetGoEnv(t)
	for _, name := range []string{"GIT_CONFIG_SYSTEM", "GIT_CONFIG_GLOBAL"} {
		file := filepath.Join(t.TempDir(), "config")
		if err := os.WriteFile(file, []byte("[core]\n\tautocrlf = true\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv(name, file)
	}
	code := runIsolated(func() int {
		if out, err := exec.Command("git", "config", "--show-origin", "--get", "core.autocrlf").Output(); len(out) > 0 {
			t.Errorf("git reads %s (%v)", out, err)
		}
		return 0
	}, io.Discard)
	if code != 0 {
		t.Fatalf("the isolated run ended with %d", code)
	}
}

// What PATH finds first can be a program that starts git, which takes the tests twice as long.
func TestRunIsolatedStartsGitItself(t *testing.T) {
	restoreEnvAfter(t)
	presetGoEnv(t)
	parts, err := exec.Command("git", "--exec-path").Output()
	if err != nil {
		t.Fatal(err)
	}
	itself := filepath.Join(strings.TrimSpace(string(parts)), "..", "..", "bin")
	git, err := exec.LookPath(filepath.Join(itself, "git"))
	if err != nil {
		t.Skipf("git is installed in another way: %v", err)
	}
	if runtime.GOOS != "windows" { // where git comes with such a program, and a script is none
		launcher := t.TempDir()
		writeExecutable(t, launcher, "git", "#!/bin/sh\nexec '"+git+"' \"$@\"\n")
		t.Setenv("PATH", launcher+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	var found string
	runIsolated(func() int { found, err = exec.LookPath("git"); return 0 }, io.Discard)
	if err != nil || filepath.Dir(found) != itself {
		t.Errorf("the tests start git with %s (%v), want the one in %s", found, err, itself)
	}
}

// The person can have exported a key, and the tests of a server with one are other tests.
func TestRunIsolatedForgetsAccounts(t *testing.T) {
	restoreEnvAfter(t)
	presetGoEnv(t)
	names := []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_BASE_URL", "CLAUDE_CODE_OAUTH_TOKEN", "OPENAI_API_KEY", "CODEX_API_KEY", "OPENAI_BASE_URL"}
	for _, name := range names {
		t.Setenv(name, "of the person")
	}
	runIsolated(func() int {
		for _, name := range names {
			if _, set := os.LookupEnv(name); set {
				t.Errorf("%s is set in the tests", name)
			}
		}
		return 0
	}, io.Discard)
}

// Many tests name their own binary as the program of an agent.
func TestRunIsolatedIsNoOtherProgram(t *testing.T) {
	const asked = "WALLFACER_TESTENV_ASKED"
	if os.Getenv(asked) != "" {
		t.Skip("the binary runs its tests although it was started as another program")
	}
	cmd := exec.Command(os.Args[0], "auth", "status")
	cmd.Env = append(os.Environ(), asked+"=1")
	out, err := cmd.CombinedOutput()
	if exit, ok := errors.AsType[*exec.ExitError](err); !ok || exit.ExitCode() != 2 || !strings.Contains(string(out), `["auth" "status"]`) {
		t.Errorf("the tests as a program end with %v and say %s", err, out)
	}
}

// TestRunIsolatedForgetsTheRepositoryOfAHook starts the tests as a hook of git
// does, which names its repository in the environment, and makes a commit in
// another folder. The repository of the hook stays as it is.
func TestRunIsolatedForgetsTheRepositoryOfAHook(t *testing.T) {
	restoreEnvAfter(t)
	presetGoEnv(t)
	run := func(dir string, args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return strings.TrimSpace(string(out))
	}
	theirs, ours := t.TempDir(), t.TempDir()
	run(theirs, "init", "-q")
	run(theirs, "commit", "-q", "--allow-empty", "-m", "theirs")
	head, gitDir := run(theirs, "rev-parse", "HEAD"), filepath.Join(theirs, ".git")

	names, err := exec.Command("git", "rev-parse", "--local-env-vars").Output()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_DIR", gitDir)
	t.Setenv("GIT_INDEX_FILE", filepath.Join(gitDir, "index"))
	code := runIsolated(func() int {
		for name := range strings.FieldsSeq(string(names)) {
			if _, set := os.LookupEnv(name); set && name != "GIT_CONFIG_COUNT" {
				t.Errorf("%s is set in the tests", name)
			}
		}
		run(ours, "init", "-q")
		run(ours, "commit", "-q", "--allow-empty", "-m", "ours")
		return 0
	}, io.Discard)
	if code != 0 {
		t.Fatalf("the isolated run ended with %d", code)
	}
	if now, err := os.ReadFile(filepath.Join(gitDir, "logs", "HEAD")); err != nil || !strings.HasSuffix(strings.TrimSpace(string(now)), "theirs") || !strings.Contains(string(now), head) {
		t.Errorf("the repository of the hook has the history %q, %v, want its one commit", now, err)
	}
}

// Only the machine of GitHub has a folder for each job, and only on Windows is it on a faster disk.
func TestUseJobFolder(t *testing.T) {
	for _, c := range []struct{ system, job, want string }{
		{"windows", "D:/job", "D:/job"},
		{"windows", "", "as it was"},
		{"linux", "/job", "as it was"},
	} {
		t.Setenv("RUNNER_TEMP", c.job)
		t.Setenv("TMP", "as it was")
		t.Setenv("TEMP", "as it was")
		useJobFolder(c.system)
		if tmp, temp := os.Getenv("TMP"), os.Getenv("TEMP"); tmp != c.want || temp != c.want {
			t.Errorf("on %s with the job's folder %q the tests use %q and %q, want %q", c.system, c.job, tmp, temp, c.want)
		}
	}
}

// stateDir is where the latere command has the socket of the computer that it connects.
func stateDir() (string, error) { return os.Getenv("XDG_STATE_HOME"), nil }
