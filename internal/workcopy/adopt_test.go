// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workcopy_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/workcopy"
)

// aWorktree returns the place of a worktree on the branch task/one, made as an earlier
// Neutron did it, with one commit of work.
func aWorktree(t *testing.T, folder string) workcopy.Copy {
	t.Helper()
	c := workcopy.Copy{Folder: folder, Dir: filepath.Join(t.TempDir(), "one", "app")}
	git(t, folder, "worktree", "add", "-q", "-b", "task/one", c.Dir)
	commit(t, c.Dir, "work.txt", "work\n")
	return c
}

func TestAdopt_KeepsTheFilesAndFreesTheRepository(t *testing.T) {
	folder := aFolder(t)
	start := git(t, folder, "rev-parse", "HEAD")
	c := aWorktree(t, folder)
	work := git(t, c.Dir, "rev-parse", "HEAD")
	write(t, c.Dir, "added.txt", "added\n")
	git(t, c.Dir, "add", "added.txt")
	write(t, c.Dir, "added.txt", "added, and changed\n")
	write(t, c.Dir, "new.txt", "new\n")
	before := git(t, c.Dir, "status", "--porcelain")

	must(t, c.Adopt(t.Context(), "task/one", start))
	same(t, "the worktrees", git(t, folder, "worktree", "list", "--porcelain"), "worktree "+resolved(t, folder)+"\nHEAD "+start+"\nbranch refs/heads/main")
	same(t, "the branches", git(t, folder, "for-each-ref", "--format=%(refname)", "refs/heads"), "refs/heads/main")

	// The person's repository forgets everything that nobody holds.
	must(t, c.Forget(t.Context(), "task/one"))
	git(t, folder, "reflog", "expire", "--expire=now", "--all")
	git(t, folder, "gc", "-q", "--prune=now")
	same(t, "the work", git(t, c.Dir, "rev-parse", "HEAD"), work)
	same(t, "the branch", git(t, c.Dir, "symbolic-ref", "HEAD"), "refs/heads/task/one")
	same(t, "the changes", git(t, c.Dir, "status", "--porcelain"), before)
	same(t, "what was added", git(t, c.Dir, "show", ":added.txt"), "added")
	git(t, c.Dir, "fsck")
	at, err := workcopy.Start(t.Context(), c.Dir)
	must(t, err)
	same(t, "the start", at, start)
	must(t, c.Adopt(t.Context(), "task/one", start)) // again changes nothing
	same(t, "the changes after the second time", git(t, c.Dir, "status", "--porcelain"), before)
}

func resolved(t *testing.T, path string) string {
	t.Helper()
	at, err := filepath.EvalSymlinks(path)
	must(t, err)
	return filepath.ToSlash(at)
}

func TestAdopt_InTheMiddleOfARebase(t *testing.T) {
	folder := aFolder(t)
	c := aWorktree(t, folder)
	commit(t, c.Dir, "a.txt", "of the task\n")
	commit(t, folder, "a.txt", "of the person\n")
	gitFails(t, c.Dir, "rebase", "main")
	start := git(t, folder, "rev-parse", "HEAD~1")
	must(t, c.Adopt(t.Context(), "task/one", start))
	must(t, c.Refresh(t.Context())) // which leaves the branch, although nothing is checked out
	write(t, c.Dir, "a.txt", "of both\n")
	git(t, c.Dir, "add", "a.txt")
	git(t, c.Dir, "-c", "core.editor=true", "rebase", "--continue")
	same(t, "the branch", git(t, c.Dir, "symbolic-ref", "HEAD"), "refs/heads/task/one")
	same(t, "the commits of the work", git(t, c.Dir, "rev-list", "--count", "main..HEAD"), "2")
}

// moved puts what is around a copy into another folder.
func moved(t *testing.T, c workcopy.Copy) workcopy.Copy {
	t.Helper()
	around := filepath.Dir(filepath.Dir(c.Dir))
	now := filepath.Join(t.TempDir(), "elsewhere")
	must(t, os.Rename(around, now))
	c.Dir = filepath.Join(now, filepath.Base(filepath.Dir(c.Dir)), filepath.Base(c.Dir))
	return c
}

// What git keeps for a worktree is found by the worktree, so what is staged and a rebase that
// is unfinished are still there.
func TestAdopt_AWorktreeThatHasMoved(t *testing.T) {
	folder := aFolder(t)
	c := aWorktree(t, folder)
	commit(t, c.Dir, "a.txt", "of the task\n")
	commit(t, folder, "a.txt", "of the person\n")
	gitFails(t, c.Dir, "rebase", "main")
	write(t, c.Dir, "added.txt", "added\n")
	git(t, c.Dir, "add", "added.txt")
	before := git(t, c.Dir, "status")

	c = moved(t, c)
	must(t, c.Adopt(t.Context(), "task/one", git(t, folder, "rev-parse", "HEAD~1")))
	same(t, "the status", git(t, c.Dir, "status"), before)
	same(t, "what was added", git(t, c.Dir, "show", ":added.txt"), "added")
	if left, _ := filepath.Glob(filepath.Join(folder, ".git", "worktrees", "*")); len(left) > 0 {
		t.Errorf("the repository still has %v", left)
	}
}

// The person has worktrees too, and what is in the files of a task is written by an agent.
func TestAdopt_LeavesTheWorktreeOfAnother(t *testing.T) {
	folder := aFolder(t)
	start := git(t, folder, "rev-parse", "HEAD")
	theirs := filepath.Join(t.TempDir(), "theirs")
	git(t, folder, "worktree", "add", "-q", "-b", "mine", theirs)
	c := aWorktree(t, folder)
	write(t, c.Dir, ".git", read(t, theirs, ".git"))
	must(t, os.RemoveAll(filepath.Join(folder, ".git", "worktrees", "app")))
	must(t, c.Adopt(t.Context(), "task/one", start))
	same(t, "the branch of the other", git(t, theirs, "symbolic-ref", "HEAD"), "refs/heads/mine")
}

func TestMovedFrom(t *testing.T) {
	t.Run("a copy", func(t *testing.T) {
		folder := aFolder(t)
		c := workcopy.Copy{Folder: folder, Dir: filepath.Join(t.TempDir(), "one", "app")}
		must(t, c.Make(t.Context(), "task/one", git(t, folder, "rev-parse", "HEAD")))
		write(t, c.Dir, "added.txt", "added\n")
		git(t, c.Dir, "add", "added.txt")
		was := c.Dir
		c = moved(t, c)
		for range 2 {
			must(t, c.MovedFrom(t.Context(), was))
			same(t, "the changes", git(t, c.Dir, "status", "--porcelain"), "A  added.txt")
		}
	})
	t.Run("a copy whose files are away", func(t *testing.T) {
		folder := aFolder(t)
		c := workcopy.Copy{Folder: folder, Dir: filepath.Join(t.TempDir(), "one", "app")}
		must(t, c.Make(t.Context(), "task/one", git(t, folder, "rev-parse", "HEAD")))
		must(t, os.RemoveAll(c.Dir))
		was := c.Dir
		c = moved(t, c)
		must(t, c.MovedFrom(t.Context(), was))
		must(t, c.Open(t.Context()))
		same(t, "the changes", git(t, c.Dir, "status", "--porcelain"), "")
	})
	// Git forgets a worktree that is not where it was, sooner or later.
	for name, files := range map[string]bool{"a worktree": true, "a worktree whose files are gone": false} {
		t.Run(name, func(t *testing.T) {
			folder := aFolder(t)
			start := git(t, folder, "rev-parse", "HEAD")
			c := aWorktree(t, folder)
			write(t, c.Dir, "added.txt", "added\n")
			git(t, c.Dir, "add", "added.txt")
			if !files {
				must(t, os.RemoveAll(c.Dir))
			}
			was := c.Dir
			c = moved(t, c)
			must(t, c.MovedFrom(t.Context(), was))
			if files {
				git(t, folder, "worktree", "prune")
			}
			must(t, c.Adopt(t.Context(), "task/one", start))
			same(t, "what was added", git(t, filepath.Join(filepath.Dir(c.Dir), ".repositories", "app.git"), "show", ":added.txt"), "added")
		})
	}
}

func TestAdopt_WhatIsLeftOfAWorktree(t *testing.T) {
	for name, test := range map[string]struct {
		cut   func(t *testing.T, folder string, c workcopy.Copy)
		state workcopy.State
		has   string
	}{
		"the branch": {func(t *testing.T, _ string, c workcopy.Copy) { must(t, os.RemoveAll(c.Dir)) }, workcopy.Away, "work\n"},
		"the files and the branch": {func(t *testing.T, folder string, _ workcopy.Copy) {
			must(t, os.RemoveAll(filepath.Join(folder, ".git", "worktrees")))
		}, workcopy.Here, "changed\n"},
		"a lock": {func(t *testing.T, folder string, c workcopy.Copy) {
			git(t, folder, "worktree", "lock", c.Dir)
			write(t, folder, ".git/worktrees/app/index.lock", "")
		}, workcopy.Here, "changed\n"},
	} {
		t.Run(name, func(t *testing.T) {
			folder := aFolder(t)
			start := git(t, folder, "rev-parse", "HEAD")
			c := aWorktree(t, folder)
			write(t, c.Dir, "work.txt", "changed\n")
			test.cut(t, folder, c)
			must(t, c.Adopt(t.Context(), "task/one", start))
			if got := c.State(); got != test.state {
				t.Errorf("the state is %d, want %d", got, test.state)
			}
			must(t, c.Open(t.Context()))
			same(t, "the file", read(t, c.Dir, "work.txt"), test.has)
			same(t, "the refs of the person", git(t, folder, "for-each-ref", "--format=%(refname)", "refs/heads"), "refs/heads/main")
			git(t, c.Dir, "add", "-A")
			git(t, c.Dir, "commit", "-q", "--allow-empty", "-m", "more")
		})
	}
}

func TestAdopt_LeavesABranchThatThePersonUses(t *testing.T) {
	folder := aFolder(t)
	start := git(t, folder, "rev-parse", "HEAD")
	c := aWorktree(t, folder)
	must(t, os.RemoveAll(c.Dir))
	git(t, folder, "worktree", "prune")
	git(t, folder, "checkout", "-q", "task/one")
	must(t, c.Adopt(t.Context(), "task/one", start))
	same(t, "the branch of the person", git(t, folder, "symbolic-ref", "HEAD"), "refs/heads/task/one")

	// They go on with it, and it is not the work of the task any more.
	theirs := commit(t, folder, "more.txt", "more\n")
	git(t, folder, "checkout", "-q", "main")
	must(t, c.Adopt(t.Context(), "task/one", start))
	same(t, "what the person has made", git(t, folder, "rev-parse", "task/one"), theirs)
}

func TestDropBranches_KeepsWorkAndWhatIsNotOurs(t *testing.T) {
	folder := aFolder(t)
	for _, branch := range []string{"task/0123abcd", "review-critic-0123abcd", "task/mine", "review-critic-mine"} {
		git(t, folder, "branch", branch)
	}
	git(t, folder, "worktree", "add", "-q", "-b", "task/11111111", filepath.Join(t.TempDir(), "app"))
	git(t, folder, "checkout", "-q", "-b", "task/22222222")
	commit(t, folder, "only-here.txt", "\n")
	git(t, folder, "branch", "task/33333333") // one of the two is enough
	git(t, folder, "checkout", "-q", "main")

	stay, err := workcopy.DropBranches(t.Context(), folder)
	must(t, err)
	same(t, "the work that is nowhere else", strings.Join(stay, " "), "task/33333333")
	same(t, "the branches", git(t, folder, "for-each-ref", "--format=%(refname:short)", "refs/heads"),
		"main\nreview-critic-mine\ntask/11111111\ntask/33333333\ntask/mine")
	if _, err := workcopy.DropBranches(t.Context(), t.TempDir()); err == nil {
		t.Error("a folder without a repository is no error")
	}
}
