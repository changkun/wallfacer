// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitref_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// git runs a command, which can fail.
func git(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...).Output()
	return strings.TrimSpace(string(out)), err
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := git(t, dir, args...)
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return out
}

// aRepository has two commits, the second one on a branch in a folder, and its branches, its tag
// and what the remote had.
func aRepository(t *testing.T) string {
	t.Helper()
	repo := testrepo.New(t, "a.txt", "a\n")
	run(t, repo, "checkout", "-q", "-b", "deep/er")
	run(t, repo, "commit", "-q", "--allow-empty", "-m", "second")
	run(t, repo, "tag", "-a", "-m", "with a text", "v1")
	run(t, repo, "update-ref", "refs/remotes/origin/main", "HEAD~1")
	run(t, repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	run(t, repo, "symbolic-ref", "refs/heads/alias", "refs/heads/deep/er")
	run(t, repo, "update-ref", "refs/wallfacer/start", "HEAD~1")
	return repo
}

// theNames are names of all kinds, of which some are of nothing.
var theNames = []string{
	"HEAD", "refs/heads/main", "refs/heads/deep/er", "refs/heads/deep", "refs/heads/alias", "refs/heads/none", "refs/heads/main/none",
	"refs/remotes/origin/main", "refs/remotes/origin/HEAD", "refs/remotes/origin/none", "refs/wallfacer/start",
	"refs/tags/v1", "v1", "deep/er", "HEAD~1", "none", "refs/heads/", "refs/heads/../heads/main",
}

// The answers are those of git, in whatever way the repository has its refs. For the most
// frequent ones git is not started.
func TestTheAnswersOfGit(t *testing.T) {
	for name, c := range map[string]struct {
		change func(t *testing.T, repo string) (dir string)
		reads  bool // without git
	}{
		"a file for each": {func(_ *testing.T, repo string) string { return repo }, true},
		"packed":          {func(t *testing.T, repo string) string { run(t, repo, "pack-refs", "--all"); return repo }, true},
		"packed and moved": {func(t *testing.T, repo string) string {
			run(t, repo, "pack-refs", "--all")
			run(t, repo, "reset", "-q", "--soft", "main")
			return repo
		}, true},
		"a commit":      {func(t *testing.T, repo string) string { run(t, repo, "checkout", "-q", "--detach"); return repo }, true},
		"no commit yet": {func(t *testing.T, repo string) string { run(t, repo, "checkout", "-q", "--orphan", "new"); return repo }, true},
		"a name of a branch": {func(t *testing.T, repo string) string {
			run(t, repo, "symbolic-ref", "HEAD", "refs/heads/alias")
			return repo
		}, true},
		"a bare repository": {func(_ *testing.T, repo string) string { return filepath.Join(repo, ".git") }, true},
		"a folder inside it": {func(t *testing.T, repo string) string {
			dir := filepath.Join(repo, "in")
			must(t, os.Mkdir(dir, 0o755))
			return dir
		}, false},
		"another working copy": {func(t *testing.T, repo string) string {
			dir := filepath.Join(t.TempDir(), "other")
			run(t, repo, "worktree", "add", "-q", "-b", "other", dir, "main")
			return dir
		}, true},
	} {
		t.Run(name, func(t *testing.T) {
			dir := c.change(t, aRepository(t))
			want, leads := map[string]string{}, map[string]string{}
			for _, name := range theNames {
				leads[name], _ = git(t, dir, "symbolic-ref", "--quiet", name)
				want[name], _ = git(t, dir, "rev-parse", "--quiet", "--verify", name+"^{commit}") // it fails when there is none
			}
			branch := run(t, dir, "branch", "--show-current")
			for _, name := range theNames {
				if got, err := gitref.Tip(t.Context(), dir, name); err != nil || got != want[name] {
					t.Errorf("%s is at %q, %v, want %q", name, got, err, want[name])
				}
				if got, _ := gitref.Follow(t.Context(), dir, name); got != leads[name] { // git refuses some of the names
					t.Errorf("%s leads to %q, want %q", name, got, leads[name])
				}
			}
			if got, err := gitref.Branch(t.Context(), dir); err != nil || got != branch {
				t.Errorf("the branch is %q, %v, want %q", got, err, branch)
			}
			if !c.reads {
				return
			}
			t.Setenv("PATH", "")
			for _, name := range []string{"HEAD", "refs/heads/main", "refs/heads/none", "refs/remotes/origin/HEAD", "refs/wallfacer/start"} {
				if got, err := gitref.Tip(t.Context(), dir, name); err != nil || got != want[name] {
					t.Errorf("without git, %s is at %q, %v, want %q", name, got, err, want[name])
				}
				if got, err := gitref.Follow(t.Context(), dir, name); err != nil || got != leads[name] {
					t.Errorf("without git, %s leads to %q, %v, want %q", name, got, err, leads[name])
				}
			}
			if got, err := gitref.Branch(t.Context(), dir); err != nil || got != branch {
				t.Errorf("without git, the branch is %q, %v, want %q", got, err, branch)
			}
		})
	}
}

// What cannot be read is not taken for a branch that is not there.
func TestADamagedList(t *testing.T) {
	repo := aRepository(t)
	run(t, repo, "pack-refs", "--all")
	must(t, os.WriteFile(filepath.Join(repo, ".git", "packed-refs"), []byte("0123 refs/heads/main\n"), 0o644))
	if got, err := gitref.Tip(t.Context(), repo, "refs/heads/main"); err == nil {
		t.Errorf("the branch is at %q", got)
	}
}

// A repository can have its refs in a table instead of files. HEAD is there as well, and names a
// branch that nobody has.
func TestARepositoryWithATable(t *testing.T) {
	repo := t.TempDir()
	if _, err := git(t, repo, "init", "-q", "-b", "main", "--ref-format=reftable"); err != nil {
		t.Skip("this git has no tables")
	}
	for _, args := range [][]string{{"config", "user.name", "Test"}, {"config", "user.email", "test@example.com"}, {"commit", "-q", "--allow-empty", "-m", "first"}} {
		run(t, repo, args...)
	}
	at := run(t, repo, "rev-parse", "HEAD")
	for name, want := range map[string]string{"HEAD": at, "refs/heads/main": at, "refs/heads/none": ""} {
		if got, err := gitref.Tip(t.Context(), repo, name); err != nil || got != want {
			t.Errorf("%s is at %q, %v, want %q", name, got, err, want)
		}
	}
	if got, err := gitref.Branch(t.Context(), repo); err != nil || got != "main" {
		t.Errorf("the branch is %q, %v", got, err)
	}
}

func TestNoRepository(t *testing.T) {
	dir := t.TempDir()
	if got, err := gitref.Tip(t.Context(), dir, "HEAD"); err == nil || !strings.Contains(err.Error(), dir) {
		t.Errorf("HEAD is at %q, %v", got, err)
	}
	if got, err := gitref.Branch(t.Context(), dir); err == nil || !strings.Contains(err.Error(), dir) {
		t.Errorf("the branch is %q, %v", got, err)
	}
}
