// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package testenv

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/harness"
)

// TestRunIsolatedRunsNoTestWithoutAHome points the temporary directory at a
// place that does not exist, so no isolated home can be made. The run function
// must not be called: it would run against the user's own home.
func TestRunIsolatedRunsNoTestWithoutAHome(t *testing.T) {
	restoreEnvAfter(t)
	presetGoEnv(t)
	missing := filepath.Join(t.TempDir(), "missing")
	for _, k := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(k, missing)
	}
	var stderr bytes.Buffer
	code := runIsolated(func() int {
		t.Error("the run function was called")
		return 0
	}, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), "create the isolated home") {
		t.Errorf("exit code = %d, diagnostics = %q; want 1 and the reason", code, stderr.String())
	}
}

// A temporary directory that is named from the current one gives a home that is
// another one as soon as a test changes the directory.
func TestRunIsolatedRunsNoTestInARelativeHome(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows names the temporary directory from its drive, also when it is set to a relative one")
	}
	restoreEnvAfter(t)
	presetGoEnv(t)
	t.Chdir(t.TempDir())
	for _, k := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(k, ".")
	}
	var stderr bytes.Buffer
	code := runIsolated(func() int {
		t.Error("the run function was called")
		return 0
	}, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), "no test ran") {
		t.Errorf("exit code = %d, diagnostics = %q; want 1 and the reason", code, stderr.String())
	}
	if left, err := os.ReadDir("."); err != nil || len(left) != 0 {
		t.Errorf("left behind: %v, %v", left, err)
	}
}

// TestRunIsolatedReportsAHomeItCannotRemove leaves a file in a directory that
// refuses removal. The run keeps its own exit code and names what is left.
func TestRunIsolatedReportsAHomeItCannotRemove(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("directory permissions do not stop the removal here")
	}
	restoreEnvAfter(t)
	presetGoEnv(t)
	var home string
	var stderr bytes.Buffer
	code := runIsolated(func() int {
		home, _ = os.UserHomeDir()
		locked := filepath.Join(home, "locked")
		if err := os.MkdirAll(filepath.Join(locked, "child"), 0o755); err != nil {
			t.Error(err)
		}
		if err := os.Chmod(locked, 0o500); err != nil {
			t.Error(err)
		}
		return 4
	}, &stderr)
	if err := os.Chmod(filepath.Join(home, "locked"), 0o700); err != nil {
		t.Error(err)
	}
	if err := os.RemoveAll(home); err != nil {
		t.Error(err)
	}
	if code != 4 || !strings.Contains(stderr.String(), "remove the isolated home "+home) {
		t.Errorf("exit code = %d, diagnostics = %q; want 4 and the directory left", code, stderr.String())
	}
}

// Without a git there is none to put in front, and a test that needs one says so itself.
func TestUseGitItselfNeedsAGit(t *testing.T) {
	restoreEnvAfter(t)
	empty := t.TempDir()
	t.Setenv("PATH", empty)
	useGitItself()
	if path := os.Getenv("PATH"); path != empty {
		t.Errorf("PATH = %q, want it as it was", path)
	}
}

// TestPinGoEnvReportsAGoCommandItCannotUse covers the ways the go command can
// fail to give its locations. Each is reported, and the variables stay unset.
func TestPinGoEnvReportsAGoCommandItCannotUse(t *testing.T) {
	cases := []struct {
		name   string
		script string // the go command; empty for none on PATH
		want   string
	}{
		{"no go command", "", "testenv: go env: "},
		{"go env fails", "#!/bin/sh\nexit 1\n", "testenv: go env: "},
		{"too few values", "#!/bin/sh\necho /cache\n", "printed 1 values for 4 variables"},
		{"no possible value", "#!/bin/sh\nprintf '\\n\\n\\na\\000b\\n'\n", "testenv: set " + goEnvVars[3]},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.script != "" && runtime.GOOS == "windows" {
				t.Skip("the stand-in go command is a shell script")
			}
			restoreEnvAfter(t)
			for _, k := range goEnvVars {
				t.Setenv(k, "")
			}
			dir := t.TempDir()
			if c.script != "" {
				writeExecutable(t, dir, "go", c.script)
			}
			t.Setenv("PATH", dir)
			var stderr bytes.Buffer
			pinGoEnv(&stderr)
			if !strings.Contains(stderr.String(), c.want) {
				t.Errorf("diagnostics = %q, want %q", stderr.String(), c.want)
			}
			for _, k := range goEnvVars {
				if v := os.Getenv(k); v != "" {
					t.Errorf("%s = %q, want it unset", k, v)
				}
			}
		})
	}
}

// TestPinGoEnvSkipsABlankValue checks that one location the go command leaves
// blank does not cost the others.
func TestPinGoEnvSkipsABlankValue(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in go command is a shell script")
	}
	restoreEnvAfter(t)
	for _, k := range goEnvVars {
		t.Setenv(k, "")
	}
	dir := t.TempDir()
	writeExecutable(t, dir, "go", "#!/bin/sh\necho /cache\necho\necho /path\necho /env\n")
	t.Setenv("PATH", dir)
	var stderr bytes.Buffer
	pinGoEnv(&stderr)
	want := map[string]string{"GOCACHE": "/cache", "GOMODCACHE": "", "GOPATH": "/path", "GOENV": "/env"}
	for k, v := range want {
		if got := os.Getenv(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	if stderr.Len() != 0 {
		t.Errorf("unexpected diagnostics: %s", stderr.String())
	}
}

// TestIsolateReportsAHomeThatDoesNotHold covers a root no process could use as
// its home.
func TestIsolateReportsAHomeThatDoesNotHold(t *testing.T) {
	for _, c := range []struct{ name, root, want string }{
		{"empty", "", "resolve the home directory"},
		{"not a possible value", "a\x00b", "set " + isolatedHomeVar},
	} {
		t.Run(c.name, func(t *testing.T) {
			restoreEnvAfter(t)
			if err := isolate(c.root); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("isolate(%q) = %v, want %q", c.root, err, c.want)
			}
		})
	}
}

func TestInheritsIsolationNeedsTheHomeToExist(t *testing.T) {
	restoreEnvAfter(t)
	t.Setenv(isolatedHomeVar, filepath.Join(t.TempDir(), "removed"))
	if inheritsIsolation() {
		t.Error("a home that no longer exists counts as an isolation in place")
	}
}

// TestAgentCLIInTheCurrentDirectoryIsHidden covers an empty PATH entry, which
// names the current directory, and one that lists the CLI's own directory.
func TestAgentCLIInTheCurrentDirectoryIsHidden(t *testing.T) {
	restoreEnvAfter(t)
	dir := t.TempDir()
	writeExecutable(t, dir, AgentCLIs[harness.Claude], "#!/bin/sh\nexit 0\n")
	if !Within(dir, dir) || Within("relative", dir) {
		t.Error("Within does not tell an absolute directory from a relative path")
	}
	t.Setenv("PATH", dir)
	if found := AgentCLIsOnPath(); len(found) != 1 || filepath.Dir(found[0]) != dir {
		t.Errorf("AgentCLIsOnPath() = %q, want the one in %s", found, dir)
	}
	t.Chdir(dir)
	if !holdsAgentCLI("") {
		t.Error("an empty PATH entry with an agent CLI in the current directory is kept")
	}
}
