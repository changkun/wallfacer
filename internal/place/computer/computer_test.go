// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/foldercopy"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/workcopy"
)

func TestMain(m *testing.M) {
	if os.Getenv(works) != "" { // see TestCopies_WhereAProgramStillWorks
		time.Sleep(time.Minute)
		return
	}
	os.Exit(testenv.RunIsolated(m))
}

// works is set for a program that only is there, which the binary of these tests is as well.
const works = "PLACE_TEST_WORKS"

// git runs git in a folder and returns what it prints.
var git = testrepo.Git

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func commit(t *testing.T, dir, name, content string) string {
	t.Helper()
	must(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
	git(t, dir, "add", name)
	git(t, dir, "commit", "-q", "-m", name)
	return testrepo.Tip(t, dir, "HEAD")
}

// begin returns a task that works in a copy of a folder, and the copy.
func begin(t *testing.T, folder string) (*store.Task, workcopy.Copy) {
	t.Helper()
	c := workcopy.Copy{Folder: folder, Dir: filepath.Join(t.TempDir(), "app")}
	must(t, c.Make(t.Context(), "task/x", testrepo.Tip(t, folder, "HEAD")))
	return &store.Task{Status: store.TaskStatusWaiting, WorktreePaths: map[string]string{folder: c.Dir}, Targets: map[string]string{folder: "main"}}, c
}

// diffOf returns what a task has changed in its only folder, and nothing when that is nothing.
func diffOf(t *testing.T, task *store.Task) string {
	t.Helper()
	patches, err := computer.New().Work(task).Patches(t.Context())
	must(t, err)
	if len(patches) == 0 {
		return ""
	}
	return patches[0].Diff
}

func shows(t *testing.T, diff string, want ...string) {
	t.Helper()
	for _, line := range want {
		if !strings.Contains(diff, line) {
			t.Errorf("the changes do not show %q:\n%s", line, diff)
		}
	}
}

func TestRepository_State(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	if now, is := computer.New().Repository(t.TempDir()).State(ctx); is || now != (place.State{}) {
		t.Errorf("a plain folder is a repository: %+v", now)
	}
	folder := testrepo.New(t, "a.txt", "a\n")
	repo := computer.New().Repository(folder)
	if now, is := repo.State(ctx); !is || now != (place.State{Branch: "main"}) {
		t.Errorf("without a remote: %v %+v", is, now)
	}

	origin := testrepo.Publish(t, folder)
	git(t, folder, "switch", "-q", "-c", "feature")
	git(t, folder, "push", "-q", "-u", "origin", "feature")
	commit(t, folder, "mine.txt", "mine\n")
	// Somebody else pushes to both branches.
	other := filepath.Join(t.TempDir(), "other")
	git(t, folder, "clone", "-q", "-c", "user.name=O", "-c", "user.email=o@example.com", origin, other)
	commit(t, other, "main.txt", "theirs\n")
	git(t, other, "push", "-q", "origin", "HEAD:main", "HEAD:feature")
	want := place.State{Branch: "feature", Follows: true, Ahead: 1, Main: "main"}
	if now, _ := repo.State(ctx); now != want {
		t.Errorf("before it is asked: %+v, want %+v", now, want)
	}
	must(t, repo.Fetch(ctx))
	want.Behind, want.BehindMain = 1, 1
	if now, _ := repo.State(ctx); now != want {
		t.Errorf("after it: %+v, want %+v", now, want)
	}
}

func TestRepository_Commits(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	empty := t.TempDir()
	testrepo.Init(t, empty)
	if computer.New().Repository(empty).HasCommit() {
		t.Error("a repository without a commit has one")
	}
	folder := testrepo.New(t, "a.txt", "a\n")
	repo := computer.New().Repository(folder)
	if branch, err := repo.Branch(ctx); branch != "main" || err != nil {
		t.Errorf("on the branch %q (%v)", branch, err)
	}
	if !repo.HasCommit() || !repo.IsMain(ctx, "main") || repo.IsMain(ctx, "other") {
		t.Error("the repository is not read as it is")
	}
	before, err := repo.Commit(ctx, "HEAD")
	must(t, err)
	if none, err := repo.Commit(ctx, strings.Repeat("0", 40)); none != "" || err != nil {
		t.Errorf("a commit that is not here is %q (%v)", none, err)
	}

	must(t, os.WriteFile(filepath.Join(folder, "a.txt"), []byte("b\n"), 0o600))
	must(t, os.WriteFile(filepath.Join(folder, "other.txt"), []byte("b\n"), 0o600))
	must(t, os.MkdirAll(filepath.Join(folder, ".git", "hooks"), 0o755))
	must(t, os.WriteFile(filepath.Join(folder, ".git", "hooks", "pre-commit"), []byte("#!/bin/sh\nexit 1\n"), 0o755))
	if files, err := repo.Save(ctx, place.Saving{Message: "save a", Files: []string{"a.txt"}, NoHooks: true}); err != nil || !slices.Equal(files, []string{"a.txt"}) {
		t.Errorf("%q are committed (%v)", files, err)
	}
	if n, err := repo.Uncommitted(ctx); n != 1 || err != nil {
		t.Errorf("%d files are not committed (%v), want the other one", n, err)
	}
	if after, _ := repo.Commit(ctx, "HEAD"); after == before || git(t, folder, "log", "-1", "--format=%s") != "save a" {
		t.Error("the file is not committed")
	}
}

func TestRepository_Branches(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	if computer.New().Repository(t.TempDir()).Exists() {
		t.Error("a plain folder is a repository")
	}
	folder := testrepo.New(t, "a.txt", "a\n")
	repo := computer.New().Repository(folder)
	must(t, repo.Switch(ctx, "feature/x", true))
	if names, err := repo.Branches(ctx); !repo.Exists() || err != nil || !slices.Equal(names, []string{"feature/x", "main"}) {
		t.Errorf("the branches are %q (%v)", names, err)
	}
	commit(t, folder, "a.txt", "theirs\n")
	// A commit that is checked out is no branch, and a tag does not change the name of one.
	git(t, folder, "tag", "main")
	git(t, folder, "checkout", "-q", "--detach")
	if names, err := repo.Branches(ctx); err != nil || !slices.Equal(names, []string{"feature/x", "main"}) {
		t.Errorf("without a branch they are %q (%v)", names, err)
	}
	git(t, folder, "tag", "-d", "main")
	must(t, repo.Switch(ctx, "main", false))
	if branch, _ := repo.Branch(ctx); branch != "main" {
		t.Errorf("on the branch %q", branch)
	}

	for name, create := range map[string]bool{"nowhere": false, "main": true} {
		err := repo.Switch(ctx, name, create)
		if refused, ok := errors.AsType[*place.Refused](err); !ok || !strings.Contains(refused.Output, name) || refused.Unwrap() == nil || err.Error() == "" {
			t.Errorf("%s: git said %+v", name, err)
		}
	}

	// The branch in an old list is gone, and a file has its name.
	must(t, os.WriteFile(filepath.Join(folder, "a.txt"), []byte("not saved\n"), 0o600))
	if err := repo.Switch(ctx, "a.txt", false); err == nil {
		t.Error("a file is checked out in place of a branch")
	}
	if text, _ := os.ReadFile(filepath.Join(folder, "a.txt")); string(text) != "not saved\n" {
		t.Errorf("the changes of the person are gone: %q", text)
	}

	commit(t, folder, "a.txt", "mine\n")
	if waits, err := repo.Unfinished(ctx); waits || err != nil {
		t.Errorf("git waits before the merge (%v)", err)
	}
	if err := exec.CommandContext(ctx, "git", "-C", folder, "merge", "-q", "feature/x").Run(); err == nil {
		t.Fatal("there is no conflict")
	}
	if waits, err := repo.Unfinished(ctx); !waits || err != nil {
		t.Errorf("git does not wait in the middle of a merge (%v)", err)
	}
	if _, err := computer.New().Repository(t.TempDir()).Branches(ctx); err == nil {
		t.Error("a plain folder has branches")
	}
}

// TestRepository_History says which lines are of the person, without the address of anybody.
func TestRepository_History(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	folder := testrepo.New(t, "a.txt", "one\ntwo\n")
	git(t, folder, "config", "user.email", "Ada@example.com")
	must(t, os.WriteFile(filepath.Join(folder, "a.txt"), []byte("one\nTWO\n"), 0o600))
	git(t, folder, "commit", "-q", "-am", "shout", "--author", "Ada <ada@example.com>", "--date", "2026-12-01T10:00:00Z")
	must(t, os.WriteFile(filepath.Join(folder, "a.txt"), []byte("one\nTWO\nthree\n"), 0o600))
	must(t, os.WriteFile(filepath.Join(folder, "new.txt"), []byte("new\n"), 0o600))

	repo := computer.New().Repository(folder)
	history, err := repo.History(ctx, "a.txt")
	must(t, err)
	if want := []place.Lines{{From: 1, To: 1}, {From: 2, To: 2, Commit: 1}, {From: 3, To: 3, Commit: -1}}; !slices.Equal(history.Lines, want) {
		t.Errorf("the lines are %+v, want %+v", history.Lines, want)
	}
	if len(history.Commits) != 2 || history.Commits[0].IsYou {
		t.Fatalf("the commits are %+v", history.Commits)
	}
	want := place.Commit{Hash: testrepo.Tip(t, folder, "HEAD"), Author: "Ada", IsYou: true, At: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC), Subject: "shout"}
	if got := history.Commits[1]; got != want {
		t.Errorf("the commit is %+v, want %+v", got, want)
	}

	if none, err := repo.History(ctx, "new.txt"); err != nil || len(none.Lines) > 0 {
		t.Errorf("a file that git does not track has %+v (%v)", none, err)
	}
	gone, leave := context.WithCancel(ctx)
	leave()
	if _, err := repo.History(gone, "a.txt"); err == nil {
		t.Error("a question that was given up has an answer")
	}
}

func TestRepository_Remote(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	folder := testrepo.New(t, "a.txt", "a\n")
	repo := computer.New().Repository(folder)
	if repo.HasRemote(ctx) {
		t.Error("there is no remote")
	}
	must(t, repo.Push(ctx)) // there is nobody to push to
	must(t, repo.Refresh(ctx))

	origin := testrepo.Publish(t, folder)
	mine := commit(t, folder, "mine.txt", "mine\n")
	must(t, repo.Push(ctx))
	if !repo.HasRemote(ctx) || testrepo.Tip(t, origin, "main") != mine {
		t.Error("the commit is not at the remote")
	}

	other := filepath.Join(t.TempDir(), "other")
	git(t, folder, "clone", "-q", "-c", "user.name=O", "-c", "user.email=o@example.com", origin, other)
	theirs := commit(t, other, "theirs.txt", "theirs\n")
	git(t, other, "tag", "v1.0.0")
	git(t, other, "push", "-q", "origin", "HEAD:main", "v1.0.0")
	must(t, repo.Refresh(ctx))
	if now, _ := repo.State(ctx); now.Behind != 1 {
		t.Errorf("behind by %d, want 1", now.Behind)
	}
	for tag, want := range map[string]bool{"v1.0.0": true, "v2.0.0": false} {
		if has, err := repo.HasTag(ctx, tag); has != want || err != nil {
			t.Errorf("the remote has %s: %v (%v)", tag, has, err)
		}
	}

	// A commit that is on no branch any more, as that of a closed pull request.
	hidden := commit(t, other, "hidden.txt", "hidden\n")
	git(t, other, "push", "-q", "origin", "HEAD:refs/pull/1/head")
	must(t, repo.FetchCommits(ctx, hidden))
	if got, err := repo.Commit(ctx, hidden); got != hidden || err != nil {
		t.Errorf("the commit is %q (%v), want it here", got, err)
	}
	if theirs == hidden {
		t.Fatal("both are one commit")
	}
}

// The changes of a task are the same whether its files are there, are away or have landed.
func TestWork_PatchesWhereverTheFilesAre(t *testing.T) {
	t.Parallel()
	folder := testrepo.New(t, "a.txt", "a\n")
	task, c := begin(t, folder)
	if diff := diffOf(t, task); diff != "" {
		t.Errorf("a task that has done nothing has changed\n%s", diff)
	}
	commit(t, c.Dir, "committed.txt", "committed\n")
	must(t, os.WriteFile(filepath.Join(c.Dir, "new.txt"), []byte("new\n"), 0o600))
	commit(t, folder, "later.txt", "of somebody else\n")

	w := computer.New().Work(task)
	shows(t, diffOf(t, task), "+committed", "+new")
	if w.Dir(folder) != c.Dir || !w.Has(folder) || len(w.Lost()) != 0 {
		t.Errorf("the files are at %q, and %q is lost", w.Dir(folder), w.Lost())
	}

	must(t, c.PutAway(t.Context(), t.TempDir()))
	shows(t, diffOf(t, task), "+committed", "+new")
	if w.Dir(folder) != "" || !w.Has(folder) || len(w.Lost()) != 0 {
		t.Errorf("the files are away and at %q, and %q is lost", w.Dir(folder), w.Lost())
	}
	if files, err := w.InConflict(t.Context()); len(files) != 0 || err != nil {
		t.Errorf("files that are away are in conflict: %q (%v)", files, err)
	}

	// It lands, and its copy is removed.
	base := testrepo.Tip(t, folder, "HEAD")
	landed := commit(t, folder, "landed.txt", "landed\n")
	task.Status, task.CommitHashes, task.BaseCommitHashes = store.TaskStatusDone, map[string]string{folder: landed}, map[string]string{folder: base}
	must(t, c.Forget(t.Context(), "task/x"))
	must(t, workcopy.Remove(c.Dir))
	shows(t, diffOf(t, task), "+landed")
	task.BaseCommitHashes = nil // as of a task from before they were recorded
	shows(t, diffOf(t, task), "+landed")
	if !slices.Equal(w.Lost(), []string{folder}) || w.Has(folder) {
		t.Errorf("%q is lost, want the folder", w.Lost())
	}
	task.CommitHashes = nil
	if diff := diffOf(t, task); diff != "" {
		t.Errorf("a task without a copy and a commit has changed\n%s", diff)
	}
}

// A copy is of no use once its work is in the repository and recorded, and may be half gone.
func TestWork_WhileItLands(t *testing.T) {
	t.Parallel()
	folder := testrepo.New(t, "a.txt", "a\n")
	task, c := begin(t, folder)
	commit(t, c.Dir, "work.txt", "work\n")
	landed, err := c.Deliver(t.Context())
	must(t, err)
	git(t, folder, "reset", "-q", "--hard", landed)
	commit(t, c.Dir, "more.txt", "more\n")
	task.CommitHashes = map[string]string{folder: landed}
	task.Status = store.TaskStatusCommitting
	shows(t, diffOf(t, task), "+more") // which is not merged

	git(t, c.Dir, "reset", "-q", "--hard", "HEAD~1")
	must(t, os.WriteFile(filepath.Join(c.Dir, "half.txt"), []byte("half\n"), 0o600))
	diff := diffOf(t, task)
	shows(t, diff, "+work")
	if strings.Contains(diff, "half") {
		t.Errorf("the changes are not those that have landed:\n%s", diff)
	}
}

func TestWork_ThatCannotBeRead(t *testing.T) {
	t.Parallel()
	folder := testrepo.New(t, "a.txt", "a\n")
	task, c := begin(t, folder)
	must(t, os.MkdirAll(filepath.Join(c.Dir, "inside"), 0o755))
	testrepo.Init(t, filepath.Join(c.Dir, "inside"))
	if diff := diffOf(t, task); diff != "" {
		t.Errorf("a repository inside the copy is a change:\n%s", diff)
	}
	must(t, os.Remove(filepath.Join(c.Dir, ".git")))
	w := computer.New().Work(task)
	if patches, err := w.Patches(t.Context()); err == nil {
		t.Errorf("patches = %+v of a copy that git cannot read", patches)
	}
	task.WorktreePaths[folder] = ""
	if !slices.Equal(w.Lost(), []string{folder}) {
		t.Errorf("%q is lost, want the folder that has no copy", w.Lost())
	}
}

// A git worktree of an older version has no note of where its work began. When its branch is gone as
// well, what is not committed is still shown.
func TestWork_WhoseBeginningIsNotKnown(t *testing.T) {
	t.Parallel()
	folder := testrepo.New(t, "a.txt", "a\n")
	worktree := filepath.Join(t.TempDir(), "app")
	git(t, folder, "worktree", "add", "-q", "-b", "task/old", worktree)
	commit(t, worktree, "committed.txt", "committed\n")
	must(t, os.WriteFile(filepath.Join(worktree, "new.txt"), []byte("new\n"), 0o600))
	task := &store.Task{WorktreePaths: map[string]string{folder: worktree}, Targets: map[string]string{folder: "gone"}}
	_, err := computer.New().Work(task).Begins(t.Context(), folder)
	if gone, ok := errors.AsType[*place.NoBranch](err); !ok || gone.Branch != "gone" {
		t.Errorf("the error is %v, want that the branch is gone", err)
	}
	diff := diffOf(t, task)
	shows(t, diff, "+new")
	if strings.Contains(diff, "+committed") {
		t.Errorf("the changes have what is committed, which cannot be told from the rest:\n%s", diff)
	}
}

// A commit that is not in the repository any more, as after the person has rewritten it, is no change.
func TestWork_ThatHasLandedAndIsGone(t *testing.T) {
	t.Parallel()
	folder := testrepo.New(t, "a.txt", "a\n")
	task := &store.Task{
		Status: store.TaskStatusDone, WorktreePaths: map[string]string{folder: filepath.Join(t.TempDir(), "removed")},
		CommitHashes: map[string]string{folder: strings.Repeat("1", 40)},
	}
	if diff := diffOf(t, task); diff != "" {
		t.Errorf("the changes are\n%s", diff)
	}
}

func TestWork_WhoseFilesAreAwayAndCannotBeRead(t *testing.T) {
	t.Parallel()
	folder := testrepo.New(t, "a.txt", "a\n")
	task, c := begin(t, folder)
	commit(t, c.Dir, "work.txt", "work\n")
	must(t, c.PutAway(t.Context(), t.TempDir()))
	must(t, os.WriteFile(filepath.Join(workcopy.At(c.Dir), "config"), []byte("no settings of git"), 0o600))
	if patches, err := computer.New().Work(task).Patches(t.Context()); err == nil {
		t.Errorf("patches = %+v of a repository that git cannot read", patches)
	}
}

func TestWork_InManyFolders(t *testing.T) {
	t.Parallel()
	one, two := testrepo.New(t, "a.txt", "a\n"), testrepo.New(t, "b.txt", "b\n")
	task, c := begin(t, one)
	_, d := begin(t, two)
	task.WorktreePaths[two], task.Targets[two] = d.Dir, "main"
	commit(t, c.Dir, "one.txt", "one\n")
	commit(t, d.Dir, "two.txt", "two\n")
	patches, err := computer.New().Work(task).Patches(t.Context())
	must(t, err)
	if len(patches) != 2 || patches[0].Folder > patches[1].Folder {
		t.Errorf("patches = %+v, want both in the order of their paths", patches)
	}

	ended, end := context.WithCancel(t.Context())
	end()
	if patches, err := computer.New().Work(task).Patches(ended); err == nil {
		t.Errorf("patches = %+v when nobody waits any more", patches)
	}
}

// A folder without git is copied, and the copy has a repository of its own.
func TestWork_InAPlainFolder(t *testing.T) {
	t.Parallel()
	folder, copied := t.TempDir(), filepath.Join(t.TempDir(), "copy")
	must(t, os.WriteFile(filepath.Join(folder, "a.txt"), []byte("a\n"), 0o600))
	must(t, foldercopy.Make(folder, copied))
	task := &store.Task{WorktreePaths: map[string]string{folder: copied}}
	must(t, os.WriteFile(filepath.Join(copied, "a.txt"), []byte("b\n"), 0o600))
	shows(t, diffOf(t, task), "-a", "+b")
	if w := computer.New().Work(task); w.Has(folder) || len(w.Lost()) != 0 {
		t.Errorf("there is nothing to compare the copy with: %v, %q", w.Has(folder), w.Lost())
	}

	must(t, os.RemoveAll(copied))
	task.SnapshotDiffs = map[string]string{folder: "as it was"}
	if diff := diffOf(t, task); diff != "as it was" {
		t.Errorf("the changes are %q, want what was recorded", diff)
	}
}

func TestWork_InConflict(t *testing.T) {
	t.Parallel()
	folder := testrepo.New(t, "a.txt", "a\n")
	task, c := begin(t, folder)
	commit(t, c.Dir, "a.txt", "mine\n")
	git(t, c.Dir, "switch", "-q", "-c", "theirs", "HEAD~1")
	commit(t, c.Dir, "a.txt", "theirs\n")
	w := computer.New().Work(task)
	if files, err := w.InConflict(t.Context()); len(files) != 0 || err != nil {
		t.Errorf("in conflict: %q (%v), want nothing", files, err)
	}
	if out, err := exec.CommandContext(t.Context(), "git", "-C", c.Dir, "merge", "task/x").CombinedOutput(); err == nil {
		t.Fatalf("no conflict: %s", out)
	}
	if files, err := w.InConflict(t.Context()); !slices.Equal(files, []string{"a.txt"}) || err != nil {
		t.Errorf("in conflict: %q (%v), want the file", files, err)
	}
	must(t, os.Remove(filepath.Join(c.Dir, ".git")))
	if files, err := w.InConflict(t.Context()); err == nil {
		t.Errorf("a copy that git cannot read has the conflicts %q", files)
	}
}

// TestWork_Unfinished asks only the copies that are there.
func TestWork_Unfinished(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	folder := testrepo.New(t, "a.txt", "a\n")
	task, c := begin(t, folder)
	task.WorktreePaths[t.TempDir()] = filepath.Join(t.TempDir(), "gone")
	waits := func() bool {
		unfinished, err := computer.New().Work(task).Unfinished(ctx)
		must(t, err)
		return unfinished
	}
	commit(t, c.Dir, "a.txt", "mine\n")
	if waits() {
		t.Error("git waits in a copy in which nothing goes on")
	}
	theirs := commit(t, folder, "a.txt", "theirs\n")
	if err := exec.CommandContext(ctx, "git", "-C", c.Dir, "fetch", "-q", folder, theirs).Run(); err != nil {
		t.Fatal(err)
	}
	if err := exec.CommandContext(ctx, "git", "-C", c.Dir, "rebase", "-q", theirs).Run(); err == nil {
		t.Fatal("there is no conflict")
	}
	if !waits() {
		t.Error("git does not wait in the middle of a rebase")
	}
}

func TestWork_Behind(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	folder := testrepo.New(t, "a.txt", "a\n")
	task, _ := begin(t, folder)
	commit(t, folder, "later.txt", "later\n")
	w := computer.New().Work(task)
	behind := func(want int) {
		t.Helper()
		if n, err := w.Behind(ctx, folder, shipchoice.LandHere); n != want || err != nil {
			t.Errorf("behind by %d (%v), want %d", n, err, want)
		}
	}
	behind(1)
	task.Syncs = &store.Syncs{}
	behind(0)
	task.Syncs = nil
	task.Targets = nil // the branch that is checked out
	behind(1)
	must(t, os.RemoveAll(folder))
	if n, err := w.Behind(ctx, folder, shipchoice.LandHere); err == nil {
		t.Errorf("behind by %d in a folder that is gone", n)
	}
}

// What the person takes out of the branch after the work has begun is no work of the task.
func TestWork_Begins_WhenTheBranchGoesBack(t *testing.T) {
	t.Parallel()
	folder := testrepo.New(t, "a.txt", "a\n")
	began := commit(t, folder, "taken.txt", "taken out later\n")
	task, c := begin(t, folder)
	commit(t, c.Dir, "work.txt", "work\n")
	git(t, folder, "reset", "-q", "--hard", "HEAD~1")
	if at, err := computer.New().Work(task).Begins(t.Context(), folder); at != began || err != nil {
		t.Errorf("the work begins at %q (%v), want %q", at, err, began)
	}
	if diff := diffOf(t, task); strings.Contains(diff, "taken out later") {
		t.Errorf("the changes of the task have what the person took out:\n%s", diff)
	}
}

// Work that was put on a later commit begins there.
func TestWork_Begins_WhenTheWorkWasPutOnALaterCommit(t *testing.T) {
	t.Parallel()
	folder := testrepo.New(t, "a.txt", "a\n")
	task, c := begin(t, folder)
	commit(t, c.Dir, "work.txt", "work\n")
	later := commit(t, folder, "later.txt", "later\n")
	must(t, c.Refresh(t.Context()))
	git(t, c.Dir, "rebase", "-q", later)
	if at, err := computer.New().Work(task).Begins(t.Context(), folder); at != later || err != nil {
		t.Errorf("the work begins at %q (%v), want %q", at, err, later)
	}
	if n, err := computer.New().Work(task).Behind(t.Context(), folder, shipchoice.LandHere); n != 0 || err != nil {
		t.Errorf("behind by %d (%v), want 0", n, err)
	}
}

func TestWork_Target(t *testing.T) {
	t.Parallel()
	folder := testrepo.New(t, "a.txt", "a\n")
	testrepo.Publish(t, folder)
	there := testrepo.Tip(t, folder, "HEAD")
	here := commit(t, folder, "a.txt", "b\n")
	git(t, folder, "switch", "-q", "-c", "other")
	want := place.Target{Branch: "main", Here: here, Remote: there, Follows: "main"}
	stored := &store.Task{Targets: map[string]string{folder: "main"}}
	if at, err := computer.New().Work(stored).Target(t.Context(), folder); at != want || err != nil {
		t.Errorf("the target is %+v (%v), want %+v", at, err, want)
	}
	want = place.Target{Branch: "other", Here: here, Follows: "other"}
	if at, err := computer.New().Work(&store.Task{}).Target(t.Context(), folder); at != want || err != nil {
		t.Errorf("the target is %+v (%v), want %+v", at, err, want)
	}
	must(t, os.Remove(filepath.Join(folder, ".git", "HEAD")))
	if at, err := computer.New().Work(stored).Target(t.Context(), folder); at.Branch != "main" || err == nil {
		t.Errorf("the target of a broken repository is %+v (%v), want the name and an error", at, err)
	}
	if at, err := computer.New().Work(&store.Task{}).Target(t.Context(), folder); at.Branch != "" || err == nil {
		t.Errorf("the target of a broken repository is %+v (%v), want an error", at, err)
	}
	gone := place.NoBranch{Folder: "/app", Branch: "main"}
	if gone.Error() != "/app has no branch main any more" {
		t.Errorf("the error is %q", gone.Error())
	}
}

// On says which commits work has to contain before it lands.
func TestTarget_On(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		at   place.Target
		land shipchoice.Land
		want []string
	}{
		"nowhere":             {place.Target{}, shipchoice.LandPush, nil},
		"only at the remote":  {place.Target{Remote: "r"}, shipchoice.LandHere, []string{"r"}},
		"by a pull request":   {place.Target{Here: "h", Remote: "r"}, shipchoice.LandPull, []string{"r"}},
		"lands here":          {place.Target{Here: "h", Remote: "r"}, shipchoice.LandHere, []string{"h"}},
		"is pushed":           {place.Target{Here: "h", Remote: "r"}, shipchoice.LandPush, []string{"h", "r"}},
		"there is no remote":  {place.Target{Here: "h"}, shipchoice.LandPush, []string{"h"}},
		"new, and by a pull ": {place.Target{Here: "h"}, shipchoice.LandPull, []string{"h"}},
	} {
		if got := c.at.On(c.land); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// Begins has an answer also when the work shares nothing with its branch, or that is gone.
func TestWork_Begins(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	folder := testrepo.New(t, "a.txt", "a\n")
	began := testrepo.Tip(t, folder, "HEAD")
	task, c := begin(t, folder)
	commit(t, c.Dir, "work.txt", "work\n")
	starts := func(what, want string) {
		t.Helper()
		if at, err := computer.New().Work(task).Begins(ctx, folder); at != want || err != nil {
			t.Errorf("%s: %q (%v), want %q", what, at, err, want)
		}
	}
	starts("on its branch", began)

	part := store.Task{Kind: store.TaskKindPart, Part: &store.Part{}, WorktreePaths: task.WorktreePaths}
	if at, err := computer.New().Work(&part).Begins(ctx, folder); at != began || err != nil {
		t.Errorf("a part begins at %q (%v), want %q", at, err, began)
	}

	git(t, c.Dir, "switch", "-q", "--orphan", "anew")
	commit(t, c.Dir, "other.txt", "another history\n")
	starts("on a history of its own", began)
	task.Targets[folder] = "gone"
	starts("when the branch is gone", began)
	must(t, workcopy.Remove(c.Dir))
	if at, err := computer.New().Work(task).Begins(ctx, folder); err == nil {
		t.Errorf("without a copy and a branch it begins at %q", at)
	}
}

func TestWork_OnTarget(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	folder := testrepo.New(t, "a.txt", "a\n")
	origin := testrepo.Publish(t, folder)
	task, c := begin(t, folder)
	is := func(what string, want bool) {
		t.Helper()
		if got, err := computer.New().Work(task).OnTarget(ctx, folder); got != want || err != nil {
			t.Errorf("%s: %v (%v), want %v", what, got, err, want)
		}
	}
	is("nothing was done", true)
	commit(t, c.Dir, "work.txt", "work\n")
	is("there is work", false)
	git(t, origin, "fetch", "-q", c.Dir, "HEAD:main")
	is("the remote has it", false) // which nothing here knows
	git(t, c.Dir, "fetch", "-q", origin, "+main:refs/remotes/origin/main")
	is("and the copy knows it", true)
	commit(t, c.Dir, "more.txt", "more\n")
	is("there is more work", false)
	task.Targets[folder] = "gone"
	is("the branch is gone", false)
	must(t, os.RemoveAll(folder))
	if got, err := computer.New().Work(task).OnTarget(ctx, folder); got || err == nil {
		t.Errorf("the work is on a branch of a folder that is gone: %v", got)
	}
}

func TestWork_Incoming(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	folder := testrepo.New(t, "a.txt", "a\n")
	task, c := begin(t, folder)
	commit(t, c.Dir, "work.txt", "work\n")
	commit(t, folder, "b.txt", "b\n")
	last := commit(t, folder, "c.txt", "c\n")
	if n, err := computer.New().Work(task).Incoming(ctx, folder, last); n != 2 || err != nil {
		t.Errorf("%d commits come in (%v), want 2", n, err)
	}
	git(t, folder, "branch", "-m", "main", "other")
	must(t, workcopy.Remove(c.Dir))
	if n, err := computer.New().Work(task).Incoming(ctx, folder, last); n != 0 || err == nil {
		t.Errorf("%d commits come into a copy that is gone", n)
	}
	plain := t.TempDir()
	here, _ := rooms(t)
	copies := makeCopies(t, here, "t1", plain)
	if n, err := here.Work(&store.Task{WorktreePaths: copies}).Incoming(ctx, plain, ""); n != 0 || err != nil {
		t.Errorf("%d commits come into a plain copy (%v)", n, err)
	}
}

func TestWork_OnlyMerged(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	here, _ := rooms(t)
	folder, plain := testrepo.New(t, "a.txt", "a\n"), t.TempDir()
	task := &store.Task{WorktreePaths: makeCopies(t, here, "t1", folder, plain), Targets: map[string]string{folder: "main"}}
	dir := task.WorktreePaths[folder]
	copied := here.Copy(folder, dir)
	only := func(what, head, before string, want bool) {
		t.Helper()
		if got, err := here.Work(task).OnlyMerged(t.Context(), folder, head, before, snapshot(t, copied)); got != want || err != nil {
			t.Errorf("%s: %v (%v), want %v", what, got, err, want)
		}
	}
	head := commit(t, dir, "work.txt", "work\n")
	before := snapshot(t, copied)
	only("nothing came in", head, before, false)
	later := commit(t, folder, "later.txt", "later\n")
	must(t, copied.Refresh(ctx, ofTask))
	git(t, dir, "rebase", "-q", later)
	only("the work is on a later commit", head, before, true)
	only("nothing is known of before", "", before, false)
	write(t, dir, "work.txt", "other work\n")
	only("and the agent has changed it", head, before, false)
	if got, err := here.Work(task).OnlyMerged(ctx, plain, head, before, before); got || err != nil {
		t.Errorf("a plain copy: %v (%v)", got, err)
	}
	must(t, workcopy.Remove(dir))
	if got, err := here.Work(task).OnlyMerged(ctx, folder, head, before, before); got || err == nil {
		t.Errorf("a copy that is gone: %v", got)
	}
}
