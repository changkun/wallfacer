// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package testenv runs a package's tests with the per-user directories pointed
// at a fresh temporary directory, a keyring of their own in place of the one of the
// system, and the coding-agent CLIs hidden from PATH, so tests never touch the
// user's real sign-in, keys or configuration and never launch a real agent.
//
// Code under test resolves per-user locations from the environment: the sign-in
// at Latere below XDG_CONFIG_HOME or in the file that LATERE_AUTH_TOKEN_FILE
// names, which is shared with the latere command line, and the one of earlier
// versions below os.UserConfigDir; ~/.latere, where the runner keeps
// user-authored agents and flows; and whatever the shells a test spawns write
// under HOME. On macOS os.UserConfigDir ignores XDG_CONFIG_HOME and resolves
// under HOME, so overriding a single variable inside one test is not enough. RunIsolated
// overrides all of them once per test process, before any test runs, and every
// child process inherits the result.
//
// Code under test also resolves the agent CLIs from PATH: a runner or handler
// built without an explicit binary path looks up claude, codex and the others
// there, and several handlers start an agent run on their own. On a developer
// machine the real CLI can authenticate from the operating system's credential
// store whatever HOME is, so such a test would run real prompts, with
// permission prompts disabled, on the developer's account. RunIsolated removes
// every PATH directory that holds one of AgentCLIs, which reproduces a CI
// runner, where none is installed. A test that needs an agent passes an
// explicit path to a fake or puts a fake on PATH itself.
package testenv

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/gitrun"
)

// AgentCLIs maps every harness that runs as a subprocess to the executable
// name the executor resolves on PATH when no explicit binary path is
// configured. The executor keeps these names as literals, so the map is kept
// truthful by tests: one fails when a registered subprocess harness has no
// entry, another launches each harness through the executor and checks that
// it ran the executable under the listed name.
var AgentCLIs = map[harness.ID]string{
	harness.Claude:   "claude",
	harness.Codex:    "codex",
	harness.Grok:     "grok",
	harness.OpenCode: "opencode",
	harness.Pi:       "pi",
}

// hidden returns the names of the executables that no test may find: the agents, and the command
// that lets sessions at latere.ai use the computer of whoever runs the tests.
func hidden() []string { return append(slices.Collect(maps.Values(AgentCLIs)), "latere") }

// AgentCLIsOnPath returns, sorted, the path exec.LookPath resolves for each
// name in AgentCLIs, and for the command of Latere. Inside a test process set up by RunIsolated it returns
// none; guard tests assert that, so a change that lets a test reach a real
// agent CLI fails instead of launching it.
func AgentCLIsOnPath() []string {
	var found []string
	for _, name := range hidden() {
		if path, err := exec.LookPath(name); err == nil {
			found = append(found, path)
		}
	}
	slices.Sort(found)
	return found
}

// goEnvVars are the go command's per-user locations. They are pinned to the
// values they resolve to under the real home, so tests that run `go build` or
// `go list` keep the developer's build cache, module cache and go env file
// instead of starting from empty ones under the isolated home.
var goEnvVars = []string{"GOCACHE", "GOMODCACHE", "GOPATH", "GOENV"}

// goEnvTimeout bounds the `go env` call so a stalled go command delays the
// test binary's start by at most this long instead of hanging it.
const goEnvTimeout = 30 * time.Second

// isolatedHomeVar names the isolated home to the processes an isolated test
// process starts. A test that checks a fatal startup path re-executes the test
// binary, and that child reaches RunIsolated again through TestMain. Its
// environment already points into the parent's home, and it leaves through
// os.Exit, which runs no deferred call: a home it made for itself would stay
// under TMPDIR for the life of the machine. The variable tells the child the
// isolation is in place, so it makes nothing and the parent removes the one
// home when its own run returns.
const isolatedHomeVar = "WALLFACER_TESTENV_HOME"

// RunIsolated runs the tests in m with HOME, USERPROFILE, XDG_CONFIG_HOME,
// XDG_DATA_HOME, XDG_STATE_HOME, XDG_CACHE_HOME, AppData and LocalAppData pointed into a fresh
// temporary directory and with every PATH directory that holds one of
// AgentCLIs removed, removes the temporary directory, and returns the exit
// code to pass to os.Exit. Git works in the folder a test starts it in, also
// when a hook of git started the tests. It runs no test when the isolation cannot be
// established. Call it from TestMain:
//
//	func TestMain(m *testing.M) { os.Exit(testenv.RunIsolated(m)) }
//
// A test binary started by an isolated test process runs its tests in the
// isolation it inherited: see isolatedHomeVar. One that is started as if it were
// another program, with words that are no flags, runs none: many tests put their own
// binary in the place of an agent, and it would run all of them again, each time.
func RunIsolated(m *testing.M) int {
	if runtime.GOOS == "windows" {
		forgetOpenedFiles()
	}
	keyring.MockInit() // the one of the system belongs to no home
	if !flag.Parsed() {
		flag.Parse()
	}
	if inheritsIsolation() && flag.NArg() > 0 {
		_, _ = fmt.Fprintf(os.Stderr, "testenv: a test started its own program with %q, which no fake in it answers; no test ran\n", flag.Args())
		return 2
	}
	return runIsolated(m.Run, os.Stderr)
}

// forgetOpenedFiles turns off the record of the files that the tests open and
// ask for. With it the go command decides whether a result can be used again, and
// for that resolves each path when the tests are over. The tests of the handlers
// touch a quarter of a million, which takes Windows more than ten minutes.
func forgetOpenedFiles() {
	if !flag.Parsed() {
		flag.Parse()
	}
	_ = flag.Set("test.testlogfile", "") // the testing package always has this flag
}

func runIsolated(run func() int, stderr io.Writer) int {
	if inheritsIsolation() {
		return run()
	}
	useJobFolder(runtime.GOOS)
	useGitItself()
	pinGoEnv(stderr)
	root, err := os.MkdirTemp("", "wallfacer-test-home-*")
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "testenv: create the isolated home: %v\n", err)
		return 1
	}
	defer func() {
		// A leftover directory is reported rather than failing the run; the
		// repository's tempdir gate is the leak detector.
		if err := os.RemoveAll(root); err != nil {
			_, _ = fmt.Fprintf(stderr, "testenv: remove the isolated home %s: %v\n", root, err)
		}
	}()
	if !filepath.IsAbs(root) {
		_, _ = fmt.Fprintf(stderr, "testenv: the isolated home %s is another one as soon as a test changes the directory; no test ran\n", root)
		return 1
	}
	if err := isolate(root); err != nil {
		_, _ = fmt.Fprintf(stderr, "testenv: %v; no test ran\n", err)
		return 1
	}
	if err := hideAgentCLIs(stderr); err != nil {
		_, _ = fmt.Fprintf(stderr, "testenv: %v; no test ran\n", err)
		return 1
	}
	return run()
}

// useJobFolder puts the temporary folders of the tests where GitHub's machine keeps those of a job. On
// Windows that is on a disk of its own, which is much faster than the one of the system: there the
// tests that make many repositories need more than the ten minutes that a package has.
func useJobFolder(system string) {
	job := os.Getenv("RUNNER_TEMP")
	if system != "windows" || job == "" {
		return
	}
	for _, name := range []string{"TMP", "TEMP"} {
		_ = os.Setenv(name, job) // without it the tests are slower, and nothing else
	}
}

// useGitItself has the tests start git and not a program that starts it. That is what PATH finds
// first with Git for Windows, and on a Mac with the git of Xcode. The tests start git tens of
// thousands of times, and each start is two processes there.
func useGitItself() {
	partsOf := func(git string) ([]byte, error) {
		return exec.CommandContext(context.Background(), git, "--exec-path").Output()
	}
	parts, err := partsOf("git")
	if err != nil {
		return // a test that needs git says so
	}
	dir := filepath.Join(strings.TrimSpace(string(parts)), "..", "..", "bin")
	if found, err := exec.LookPath("git"); err == nil && filepath.Dir(found) == dir {
		return
	}
	git, err := exec.LookPath(filepath.Join(dir, "git"))
	if err != nil {
		return // git is installed in another way, and works as it was found
	}
	if same, err := partsOf(git); err != nil || !bytes.Equal(same, parts) {
		return
	}
	_ = os.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH")) // without it the tests are slower, and nothing else
}

// pathTools are executables the tests run through PATH. Removing a directory
// removes everything in it, so hideAgentCLIs reports when that leaves one of
// these unresolvable: tests that run it would otherwise fail without saying
// why.
var pathTools = []string{"git", "go"}

// hideAgentCLIs removes from PATH every directory that holds one of AgentCLIs,
// keeping the remaining entries in order, then confirms exec.LookPath resolves
// none of the CLIs. A directory is removed whole because a PATH lookup cannot
// skip a single file in it.
func hideAgentCLIs(stderr io.Writer) error {
	var kept, removed []string
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if holdsAgentCLI(dir) {
			removed = append(removed, dir)
		} else {
			kept = append(kept, dir)
		}
	}
	if len(removed) > 0 {
		var resolvable []string
		for _, tool := range pathTools {
			if _, err := exec.LookPath(tool); err == nil {
				resolvable = append(resolvable, tool)
			}
		}
		if err := os.Setenv("PATH", strings.Join(kept, string(os.PathListSeparator))); err != nil {
			return fmt.Errorf("set PATH: %w", err)
		}
		for _, tool := range resolvable {
			if _, err := exec.LookPath(tool); err != nil {
				_, _ = fmt.Fprintf(stderr, "testenv: removing %s from PATH to hide the agent CLIs also hides %s; tests that run it fail\n", strings.Join(removed, string(os.PathListSeparator)), tool)
			}
		}
	}
	if found := AgentCLIsOnPath(); len(found) > 0 {
		return fmt.Errorf("agent CLIs still resolve from PATH: %s", strings.Join(found, ", "))
	}
	return nil
}

// holdsAgentCLI reports whether dir contains one of the hidden executables.
// The probe path is joined by hand: given a path with a separator,
// exec.LookPath checks that one file, adding the PATHEXT extensions on
// Windows, instead of searching PATH, and filepath.Join would reduce
// "./claude" to "claude".
func holdsAgentCLI(dir string) bool {
	if dir == "" {
		dir = "." // an empty PATH entry names the current directory
	}
	for _, name := range hidden() {
		if _, err := exec.LookPath(dir + string(filepath.Separator) + name); err == nil {
			return true
		}
	}
	return false
}

// inheritsIsolation reports whether this process was started by an isolated
// test process and still holds what that process set up: isolatedHomeVar names
// a directory that exists, the home, config and cache directories resolve
// inside it, and PATH resolves no agent CLI. Each condition is checked instead
// of trusting the variable, so a value left in a shell, or a child started
// with a different HOME or PATH, gets a full isolation of its own.
func inheritsIsolation() bool {
	root := os.Getenv(isolatedHomeVar)
	if root == "" {
		return false
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return false
	}
	for _, resolve := range []func() (string, error){os.UserHomeDir, os.UserConfigDir, os.UserCacheDir} {
		if dir, err := resolve(); err != nil || !Within(dir, root) {
			return false
		}
	}
	return len(AgentCLIsOnPath()) == 0
}

// isolate points every per-user directory variable into root, has git read no
// settings of the computer, records root in isolatedHomeVar for the processes
// this one starts, then confirms that the standard library resolves the home,
// config and cache directories inside it.
func isolate(root string) error {
	vars := [][2]string{
		{isolatedHomeVar, root},
		{"HOME", root},
		{"USERPROFILE", root},
		{"XDG_CONFIG_HOME", filepath.Join(root, ".config")},
		{"XDG_DATA_HOME", filepath.Join(root, ".local", "share")},
		{"XDG_STATE_HOME", filepath.Join(root, ".local", "state")},
		{"XDG_CACHE_HOME", filepath.Join(root, ".cache")},
		{"AppData", filepath.Join(root, "AppData", "Roaming")},
		{"LocalAppData", filepath.Join(root, "AppData", "Local")},
		{"SHELL", shell()},
		// A test binary built with the race detector sleeps a second before it
		// exits, once for every child a test starts from it.
		{"GORACE", strings.TrimSpace(os.Getenv("GORACE") + " atexit_sleep_ms=0")},
		// The settings of the computer say how files are written, and Git for
		// Windows comes with some that a test does not expect.
		{"GIT_CONFIG_NOSYSTEM", "1"},
		// After a commit git tidies the repository in a process of its own,
		// while the test already copies or removes the folder.
		{"GIT_CONFIG_COUNT", "2"},
		{"GIT_CONFIG_KEY_0", "maintenance.auto"}, {"GIT_CONFIG_VALUE_0", "false"},
		{"GIT_CONFIG_KEY_1", "gc.auto"}, {"GIT_CONFIG_VALUE_1", "0"},
	}
	for _, kv := range vars {
		if err := os.Setenv(kv[0], kv[1]); err != nil {
			return fmt.Errorf("set %s: %w", kv[0], err)
		}
	}
	// The first is read in place of the settings of git in HOME, the second in place of the sign-in
	// at Latere there.
	for _, name := range []string{"GIT_CONFIG_GLOBAL", "LATERE_AUTH_TOKEN_FILE"} {
		if err := os.Unsetenv(name); err != nil {
			return err
		}
	}
	if err := forgetAccounts(); err != nil {
		return err
	}
	resolvers := []struct {
		name    string
		resolve func() (string, error)
	}{
		{"home", os.UserHomeDir},
		{"config", os.UserConfigDir},
		{"cache", os.UserCacheDir},
	}
	for _, r := range resolvers {
		dir, err := r.resolve()
		if err != nil {
			return fmt.Errorf("resolve the %s directory: %w", r.name, err)
		}
		if !Within(dir, root) {
			return fmt.Errorf("the %s directory resolves to %s, outside the isolated home %s", r.name, dir, root)
		}
	}
	return gitrun.LeaveOuter()
}

// forgetAccounts takes away the keys and addresses with which the agents of the person get in to
// an account, such as an exported ANTHROPIC_API_KEY. With one, the server asks the program of the
// account before each turn whether somebody is signed in, and that program is a fake in a test.
func forgetAccounts() error {
	for id := range AgentCLIs {
		login, _ := harness.LoginOf(id)
		for _, name := range append([]string{login.Token, login.Key, login.Reads, login.Address}, login.Over...) {
			if name == "" { // the program has no such variable
				continue
			}
			if err := os.Unsetenv(name); err != nil {
				return err
			}
		}
	}
	return nil
}

// pinGoEnv sets each unset variable in goEnvVars to the value `go env` reports
// for it. It must run before isolate changes HOME, since the defaults derive
// from it. A failure is reported and leaves the variables unset, which costs
// tests that run the go command an empty cache but isolates nothing less.
func pinGoEnv(stderr io.Writer) {
	var unset []string
	for _, k := range goEnvVars {
		if os.Getenv(k) == "" {
			unset = append(unset, k)
		}
	}
	if len(unset) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), goEnvTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "go", append([]string{"env"}, unset...)...).Output()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "testenv: go env: %v; the go command in tests uses caches under the isolated home\n", err)
		return
	}
	values := strings.Split(strings.TrimRight(string(out), "\r\n"), "\n")
	if len(values) != len(unset) {
		_, _ = fmt.Fprintf(stderr, "testenv: go env printed %d values for %d variables; the go command in tests uses caches under the isolated home\n", len(values), len(unset))
		return
	}
	for i, k := range unset {
		v := strings.TrimSpace(values[i])
		if v == "" {
			continue
		}
		if err := os.Setenv(k, v); err != nil {
			_, _ = fmt.Fprintf(stderr, "testenv: set %s: %v\n", k, err)
		}
	}
}

// Within reports whether path is dir or lies below it.
func Within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}
