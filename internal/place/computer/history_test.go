// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// workIn returns a task with a copy of a folder, in which work.txt is committed and new.txt is not,
// and the path of the copy.
func workIn(t *testing.T, here place.Place, folder string) (place.Work, *store.Task, string) {
	t.Helper()
	_, dir := oneCopy(t, here, folder)
	task := &store.Task{WorktreePaths: map[string]string{folder: dir}}
	return here.Work(task), task, dir
}

func TestWork_Changed(t *testing.T) {
	t.Parallel()
	here, _ := rooms(t)
	repo, plain := testrepo.New(t, "a.txt", "a"), t.TempDir()
	write(t, plain, "a.txt", "a")
	changed := func(w place.Work, folder string, want ...string) {
		t.Helper()
		if files, err := w.Changed(t.Context(), folder); err != nil || !slices.Equal(files, want) {
			t.Errorf("changed are %v (%v), want %v", files, err, want)
		}
	}
	work, _, dir := workIn(t, here, repo)
	changed(work, repo, "new.txt", "work.txt")
	write(t, dir, "work.txt", "once more")
	write(t, dir, "sub/a b.txt", "a")
	must(t, os.Remove(filepath.Join(dir, "a.txt")))
	git(t, dir, "init", "-q", "tool")
	commit(t, repo, "later.txt", "of the person")
	changed(work, repo, "a.txt", "new.txt", "sub/a b.txt", "work.txt")
	must(t, os.RemoveAll(filepath.Join(dir, "tool")))
	left, err := work.PutAway(t.Context())
	must(t, err)
	must(t, here.Delete(t.Context(), left))
	changed(work, repo, "a.txt", "new.txt", "sub/a b.txt", "work.txt")

	must(t, os.RemoveAll(here.Room("t1")))
	work, task, dir := workIn(t, here, plain)
	changed(work, plain, "new.txt", "work.txt")
	first := git(t, dir, "rev-list", "--max-parents=0", "HEAD")
	if at, err := work.Begins(t.Context(), plain); at != first || err != nil {
		t.Errorf("the work begins at %q (%v), want %q", at, err, first)
	}
	must(t, os.RemoveAll(filepath.Join(task.WorktreePaths[plain], ".git", "refs")))
	if _, err := work.Changed(t.Context(), plain); err == nil {
		t.Error("git reads what it cannot read")
	}
}

// What the changes are is not known where the work has nothing in common with its target.
func TestWork_ChangedOnAHistoryOfItsOwn(t *testing.T) {
	t.Parallel()
	here, _ := rooms(t)
	repo := testrepo.New(t, "a.txt", "a")
	work, _, dir := workIn(t, here, repo)
	git(t, dir, "switch", "-q", "--orphan", "anew")
	commit(t, dir, "other.txt", "another history")
	if files, err := work.Changed(t.Context(), repo); err == nil {
		t.Errorf("changed are %v", files)
	}
	if at, err := work.Begins(t.Context(), repo); err != nil || at != testrepo.Tip(t, repo, "main") {
		t.Errorf("the work begins at %q (%v)", at, err)
	}
}

func TestWork_Commits(t *testing.T) {
	t.Parallel()
	here, _ := rooms(t)
	repo, plain := testrepo.New(t, "a.txt", "a"), t.TempDir()
	write(t, plain, "a.txt", "a")
	for _, folder := range []string{repo, plain} {
		must(t, os.RemoveAll(here.Room("t1")))
		work, _, dir := workIn(t, here, folder)
		first := testrepo.Tip(t, dir, "HEAD")
		second := commit(t, dir, "a.txt", strings.Repeat("a long line\n", 1<<18))
		commits, err := work.Commits(t.Context(), folder, second)
		if err != nil || len(commits) != 2 || commits[0].Hash != first || commits[1].Hash != second {
			t.Fatalf("the commits are %+v (%v)", commits, err)
		}
		if c := commits[0]; c.Subject != "work.txt" || c.Author != git(t, dir, "log", "-1", "--format=%an") || time.Since(c.At) > time.Hour || !strings.Contains(c.Patch, "\n+work") || c.Cut {
			t.Errorf("the first commit is %+v", c)
		}
		if commits[1].Patch != "" {
			t.Error("a commit that is known has a patch")
		}
		if commits, err = work.Commits(t.Context(), folder); err != nil || !commits[1].Cut {
			t.Errorf("the patch of the second commit is whole, with %d characters (%v)", len(commits[1].Patch), err)
		}
	}
	must(t, os.RemoveAll(here.Room("t1")))
	work := here.Work(&store.Task{WorktreePaths: makeCopies(t, here, "t1", repo)})
	if commits, err := work.Commits(t.Context(), repo); len(commits) != 0 || err != nil {
		t.Errorf("a copy without work has the commits %+v (%v)", commits, err)
	}
	must(t, os.RemoveAll(here.Room("t1")))
	if _, err := work.Commits(t.Context(), repo); !errors.Is(err, place.ErrLost) {
		t.Errorf("without a copy the error is %v", err)
	}
}

// An agent can have joined another history to that of a plain copy, so that nothing says where the
// work begins. And it can have left a repository that git cannot read.
func TestWork_CommitsThatAreNotKnown(t *testing.T) {
	t.Parallel()
	here, _ := rooms(t)
	repo, plain := testrepo.New(t, "a.txt", "a"), t.TempDir()
	write(t, plain, "a.txt", "a")
	work, _, dir := workIn(t, here, plain)
	before := testrepo.Tip(t, dir, "HEAD")
	git(t, dir, "switch", "-q", "--orphan", "anew")
	commit(t, dir, "other.txt", "another history")
	git(t, dir, "merge", "-q", "--allow-unrelated-histories", "--no-edit", before)
	if _, err := work.Commits(t.Context(), plain); err == nil || err.Error() != "commit history snapshot has multiple roots" {
		t.Errorf("the error is %v", err)
	}
	must(t, os.RemoveAll(filepath.Join(dir, ".git", "refs")))
	if _, err := work.Commits(t.Context(), plain); err == nil || !strings.HasPrefix(err.Error(), "commit history snapshot root: ") {
		t.Errorf("the error is %v", err)
	}
	work, _, dir = workIn(t, here, repo)
	git(t, dir, "switch", "-q", "--orphan", "anew")
	commit(t, dir, "other.txt", "another history")
	if _, err := work.Commits(t.Context(), repo); err == nil || !strings.HasPrefix(err.Error(), "commit history merge base: ") {
		t.Errorf("the error is %v", err)
	}
}

func TestWork_Replaced(t *testing.T) {
	t.Parallel()
	here, _ := rooms(t)
	repo := testrepo.New(t, "a.txt", "a")
	work, _, dir := workIn(t, here, repo)
	kept, amended, unknown := testrepo.Tip(t, dir, "HEAD"), commit(t, dir, "b.txt", "b"), strings.Repeat("1", 40)
	git(t, dir, "commit", "-q", "--amend", "-m", "anew")
	if gone, err := work.Replaced(t.Context(), repo, kept, amended, unknown); err != nil || !slices.Equal(gone, []string{amended, unknown}) {
		t.Errorf("replaced are %v (%v), want %s and the one that is nowhere", gone, err, amended)
	}
	ended, end := context.WithCancel(t.Context())
	end()
	if gone, err := work.Replaced(ended, repo, strings.Repeat("2", 40)); err == nil || !strings.HasPrefix(err.Error(), "look for a commit of the task: ") {
		t.Errorf("replaced are %v (%v), although nobody has looked", gone, err)
	}
}
