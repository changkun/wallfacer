// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workcopy_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/workcopy"
)

// failingGit puts a git in front of the one of the computer, whose nth command fails when at
// says so. It returns a function that sets n, or 0 for a git that works, and one that says
// whether the command was reached.
func failingGit(t *testing.T) (failAt func(n int), reached func() bool) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the git in front is a script")
	}
	ours, err := exec.LookPath("git")
	must(t, err)
	dir := t.TempDir()
	write(t, dir, "git", `#!/bin/sh
read left < "$FAILING_GIT/left"
echo $((left - 1)) > "$FAILING_GIT/left"
if [ "$left" = 1 ]; then echo "this command fails" >&2; exit 128; fi
exec "`+ours+`" "$@"
`)
	must(t, os.Chmod(filepath.Join(dir, "git"), 0o755))
	write(t, dir, "left", "0\n")
	t.Setenv("FAILING_GIT", dir)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return func(n int) { write(t, dir, "left", strconv.Itoa(n)+"\n") }, func() bool {
		left, err := strconv.Atoi(strings.TrimSpace(read(t, dir, "left")))
		must(t, err)
		return left <= 0
	}
}

// Whatever fails in the middle, the work is still there and the same again gets to the end.
func TestCopy_AfterAnyCommandOfGitHasFailed(t *testing.T) {
	failAt, reached := failingGit(t)

	// Each has the last commit on the branch task/one, and in work.txt what is not committed.
	aWorkingCopy := func(t *testing.T, folder string) (workcopy.Copy, string) {
		c := aCopy(t, folder, "one")
		work := commit(t, c.Dir, "work.txt", "work\n")
		write(t, c.Dir, "work.txt", "changed\n")
		return c, work
	}
	for name, test := range map[string]struct {
		begin func(t *testing.T, folder string) (c workcopy.Copy, work string)
		do    func(t *testing.T, c workcopy.Copy, start string) error
	}{
		"put away": {aWorkingCopy, func(t *testing.T, c workcopy.Copy, _ string) error {
			if c.State() == workcopy.Away {
				return nil
			}
			return c.PutAway(t.Context(), t.TempDir())
		}},
		"open": {func(t *testing.T, folder string) (workcopy.Copy, string) {
			c, work := aWorkingCopy(t, folder)
			must(t, c.PutAway(t.Context(), t.TempDir()))
			commit(t, folder, "theirs.txt", "theirs\n")
			git(t, folder, "tag", "v1")
			return c, work
		}, func(t *testing.T, c workcopy.Copy, _ string) error { return c.Open(t.Context()) }},
		"rebuild": {func(t *testing.T, folder string) (workcopy.Copy, string) {
			c := aCopy(t, folder, "one")
			write(t, c.Dir, "work.txt", "changed\n")
			must(t, os.RemoveAll(filepath.Join(filepath.Dir(c.Dir), workcopy.Repositories)))
			return c, git(t, folder, "rev-parse", "HEAD")
		}, func(t *testing.T, c workcopy.Copy, _ string) error {
			if err := c.Open(t.Context()); !errors.Is(err, workcopy.ErrLost) {
				return err
			}
			return c.Rebuild(t.Context(), "task/one")
		}},
		"adopt": {func(t *testing.T, folder string) (workcopy.Copy, string) {
			c := workcopy.Copy{Folder: folder, Dir: filepath.Join(t.TempDir(), "one", "app")}
			git(t, folder, "worktree", "add", "-q", "-b", "task/one", c.Dir)
			work := commit(t, c.Dir, "work.txt", "work\n")
			write(t, c.Dir, "work.txt", "changed\n")
			write(t, c.Dir, "added.txt", "added\n")
			git(t, c.Dir, "add", "added.txt")
			return c, work
		}, func(t *testing.T, c workcopy.Copy, start string) error {
			return c.Adopt(t.Context(), "task/one", start)
		}},
		"deliver": {aWorkingCopy, func(t *testing.T, c workcopy.Copy, _ string) error {
			_, err := c.Deliver(t.Context())
			return err
		}},
	} {
		t.Run(name, func(t *testing.T) {
			failAt(0)
			fresh := aFolder(t)
			start := git(t, fresh, "rev-parse", "HEAD")
			for n := 1; ; n++ {
				folder := t.TempDir()
				must(t, os.CopyFS(folder, os.DirFS(fresh)))
				c, work := test.begin(t, folder)

				failAt(n)
				err := test.do(t, c, start)
				end := !reached()
				failAt(0)
				if end && err != nil {
					t.Fatalf("nothing failed, and still: %v", err)
				}
				if err := test.do(t, c, start); err != nil {
					t.Fatalf("again after command %d has failed (%v): %v", n, err, err)
				}
				must(t, c.Open(t.Context()))
				same(t, "the work", git(t, c.Dir, "rev-parse", "task/one"), work)
				same(t, "the file", read(t, c.Dir, "work.txt"), "changed\n")
				same(t, "a file that nobody changed", git(t, c.Dir, "status", "--porcelain", "a.txt"), "")
				same(t, "the branches of the person", git(t, folder, "for-each-ref", "--format=%(refname)", "refs/heads"), "refs/heads/main")
				if t.Failed() {
					t.Fatalf("after command %d has failed: %v", n, err)
				}
				if end {
					return
				}
			}
		})
	}
}

// A copy that is made or forgotten can be left half way. The next start then begins again.
func TestMakeAndForget_AfterAnyCommandOfGitHasFailed(t *testing.T) {
	failAt, reached := failingGit(t)
	folder := aFolder(t)
	start, before := git(t, folder, "rev-parse", "HEAD"), all(t, folder)
	for n, end := 1, false; !end; n++ {
		c := workcopy.Copy{Folder: folder, Dir: filepath.Join(t.TempDir(), "one", "app")}
		failAt(n)
		err := c.Make(t.Context(), "task/one", start)
		if end = !reached(); !end && err == nil && c.State() != workcopy.Here {
			t.Fatalf("command %d has failed, and nobody says so", n)
		}
		failAt(0)
		if c.State() == workcopy.Lost {
			must(t, c.Make(t.Context(), "task/one", start))
		}
		must(t, c.Open(t.Context()))
		same(t, "the branch", git(t, c.Dir, "rev-parse", "--symbolic-full-name", "HEAD"), "refs/heads/task/one")
		same(t, "the changes", git(t, c.Dir, "status", "--porcelain"), "")
		must(t, c.Forget(t.Context(), "task/one"))
		same(t, "the refs of the person", all(t, folder), before)
	}

	for n, end := 1, false; !end; n++ {
		worktree := aWorktree(t, folder)
		failAt(n)
		err := worktree.Forget(t.Context(), "task/one")
		if end = !reached(); !end && err == nil {
			t.Fatalf("command %d has failed, and nobody says so", n)
		}
		failAt(0)
		must(t, worktree.Forget(t.Context(), "task/one"))
		same(t, "the refs of the person", all(t, folder), before)
		same(t, "the worktrees", git(t, folder, "worktree", "list", "--porcelain"),
			"worktree "+resolved(t, folder)+"\nHEAD "+start+"\nbranch refs/heads/main")
	}
}
