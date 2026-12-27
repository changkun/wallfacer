// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package testrepo_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// A copy is a repository of its own, and git starts nothing in it that outlives
// the command.
func TestNew(t *testing.T) {
	first, second := testrepo.New(t, "a.txt", "one\n"), testrepo.New(t, "a.txt", "one\n")
	if err := os.WriteFile(filepath.Join(first, "a.txt"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, first, "commit", "-qam", "second")

	for dir, want := range map[string]string{first: "second\ninit", second: "init"} {
		if got := git(t, dir, "log", "--format=%s", "main"); got != want {
			t.Errorf("commits = %q, want %q", got, want)
		}
		if got := git(t, dir, "status", "--porcelain"); got != "" {
			t.Errorf("status = %q, want a clean repository", got)
		}
		if got := git(t, dir, "config", "--local", "maintenance.auto"); got != "false" {
			t.Errorf("maintenance.auto = %q, want false", got)
		}
	}
}

func TestInit_KeepsTheFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	testrepo.Init(t, dir)
	if got := git(t, dir, "status", "--porcelain"); got != "?? a.txt" {
		t.Errorf("status = %q, want the file as a new one", got)
	}
}

func TestAtHost(t *testing.T) {
	for _, readable := range []bool{true, false} {
		dir := testrepo.New(t, "a.txt", "one\n")
		testrepo.AtHost(t, dir, "git@example.com:acme/app.git", readable)
		if got := git(t, dir, "remote", "get-url", "origin"); got != "git@example.com:acme/app.git" {
			t.Errorf("the address is %s", got)
		}
		out, err := exec.CommandContext(t.Context(), "git", "-C", dir, "ls-remote", "origin", "HEAD").CombinedOutput()
		if want := git(t, dir, "rev-parse", "HEAD"); (err == nil) != readable || strings.Contains(string(out), want) != readable {
			t.Errorf("readable %v: the host answers %q, %v", readable, out, err)
		}
	}
}
