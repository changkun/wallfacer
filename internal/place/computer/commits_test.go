// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// eachKind runs a test with a copy of a repository and with one of a folder without a history. Both
// folders have a file a.txt, and in both copies work.txt is committed and new.txt is not.
func eachKind(t *testing.T, test func(t *testing.T, here place.Place, folder string, c place.Copy, dir string)) {
	t.Helper()
	for name, folder := range map[string]string{"a repository": testrepo.New(t, "a.txt", "a\n"), "a folder": t.TempDir()} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			write(t, folder, "a.txt", "a\n")
			here, _ := rooms(t)
			c, dir := oneCopy(t, here, folder)
			test(t, here, folder, c, dir)
		})
	}
}

// saved commits all that is in a copy.
func saved(t *testing.T, c place.Copy, message string) {
	t.Helper()
	_, err := c.Pending(t.Context())
	must(t, err)
	must(t, c.Save(t.Context(), message, true))
}

func TestCopy_Save(t *testing.T) {
	t.Parallel()
	eachKind(t, func(t *testing.T, _ place.Place, _ string, c place.Copy, dir string) {
		stat, err := c.Pending(t.Context())
		if err != nil || !strings.Contains(stat, "new.txt | 1 +") || strings.Contains(stat, "work.txt") {
			t.Errorf("what is not committed is %q (%v)", stat, err)
		}
		must(t, c.Save(t.Context(), "add new.txt", true))
		if got := git(t, dir, "log", "-1", "--format=%an: %s"); got != c.Author(t.Context())+": add new.txt" {
			t.Errorf("the commit is %q", got)
		}
		if stat, err := c.Pending(t.Context()); stat != "" || err != nil {
			t.Errorf("after the commit there is still %q (%v)", stat, err)
		}
	})
}

// A hook of the person keeps work from being committed, but not what is only to get to another computer.
func TestCopy_Save_WithHooks(t *testing.T) {
	t.Parallel()
	here, _ := rooms(t)
	repo := testrepo.New(t, "a.txt", "a")
	hooks := filepath.Join(repo, ".git", "hooks")
	must(t, os.MkdirAll(hooks, 0o755))
	must(t, os.WriteFile(filepath.Join(hooks, "pre-commit"), []byte("#!/bin/sh\necho it is Friday; exit 1\n"), 0o700))
	testrepo.Configure(t, repo, "core.hooksPath", filepath.ToSlash(hooks))
	planned, err := here.Plan("t1", []string{repo})
	must(t, err)
	c := here.Copy(repo, planned[repo])
	_, err = c.Make(t.Context(), ofTask, "")
	must(t, err)
	write(t, planned[repo], "new.txt", "new")
	stat, err := c.Pending(t.Context())
	must(t, err)
	err = c.Save(t.Context(), "add new.txt", true)
	said, ok := errors.AsType[*place.Refused](err)
	if !ok || said.Output != "it is Friday" || !strings.HasPrefix(said.Error(), "git commit in "+repo+": ") {
		t.Errorf("the hook said %v", err)
	}
	if again, err := c.Pending(t.Context()); again != stat || err != nil {
		t.Errorf("after that there is %q (%v), want %q", again, err, stat)
	}
	must(t, c.Save(t.Context(), "add new.txt", false))
}

func TestCopy_Pending_Fails(t *testing.T) {
	t.Parallel()
	here, _ := rooms(t)
	repo := testrepo.New(t, "a.txt", "a")
	c, dir := oneCopy(t, here, repo)
	lock := filepath.Join(repositoryOf(dir), "index.lock")
	must(t, os.WriteFile(lock, nil, 0o600))
	if stat, err := c.Pending(t.Context()); stat != "" || err == nil || !strings.HasPrefix(err.Error(), "git add in "+repo+": ") {
		t.Errorf("in a copy that is locked there is %q (%v)", stat, err)
	}
	must(t, os.Remove(filepath.Join(dir, ".git")))
	if stat, err := c.Pending(t.Context()); stat != "" || err == nil || !strings.HasPrefix(err.Error(), "git status in "+repo+": ") {
		t.Errorf("in a copy without a repository there is %q (%v)", stat, err)
	}
}

func TestCopy_ReturnTo(t *testing.T) {
	t.Parallel()
	eachKind(t, func(t *testing.T, _ place.Place, _ string, c place.Copy, dir string) {
		must(t, c.ReturnTo(t.Context(), "task/x")) // nothing to do
		if c.Plain() {
			return
		}
		git(t, dir, "switch", "-q", "-c", "own")
		last := commit(t, dir, "own.txt", "own")
		must(t, c.ReturnTo(t.Context(), "task/x"))
		if got := git(t, dir, "branch", "--show-current"); got != "task/x" || testrepo.Tip(t, repositoryOf(dir), "task/x") != last {
			t.Errorf("the copy is on %s, which is not at its last commit", got)
		}
		git(t, dir, "switch", "-q", "--detach", "HEAD~1")
		if err := c.ReturnTo(t.Context(), "task/x"); !errors.Is(err, place.ErrLeftBranch) || !strings.Contains(err.Error(), "which has other commits: task/x in ") {
			t.Errorf("the branch has a commit that the copy does not have: %v", err)
		}
		must(t, os.WriteFile(filepath.Join(repositoryOf(dir), "index.lock"), nil, 0o600))
		git(t, dir, "update-ref", "refs/heads/task/x", "HEAD")
		if err := c.ReturnTo(t.Context(), "task/x"); err == nil || !strings.HasPrefix(err.Error(), "git checkout -B task/x in ") {
			t.Errorf("a copy that is locked: %v", err)
		}
	})
}

func TestCopy_Abandon(t *testing.T) {
	t.Parallel()
	here, _ := rooms(t)
	c, dir := oneCopy(t, here, testrepo.New(t, "a.txt", "a"))
	first := testrepo.Tip(t, repositoryOf(dir), "HEAD")
	git(t, dir, "switch", "-q", "-c", "other", "HEAD~1")
	commit(t, dir, "work.txt", "other")
	git(t, dir, "switch", "-q", "task/x")
	// A rebase on a commit that has the same file stops.
	out, err := exec.CommandContext(t.Context(), "git", "-C", dir, "rebase", "other").CombinedOutput()
	if err == nil || c.Whole(t.Context()) == nil {
		t.Fatalf("the rebase has not stopped: %s", out)
	}
	must(t, c.Abandon(t.Context()))
	must(t, c.Whole(t.Context()))
	if got := git(t, dir, "rev-parse", "HEAD"); got != first || read(t, filepath.Join(dir, "new.txt")) != "new" {
		t.Errorf("the copy is at %s, want %s and what was not committed", got, first)
	}
	must(t, c.Abandon(t.Context())) // nothing to do
}
