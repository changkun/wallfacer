// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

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
