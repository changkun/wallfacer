// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
)

// takeBack has git undo the work of a task, and makes the task for it.
func (b *bench) takeBack(task *store.Task) (*store.Task, runner.TakenBack) {
	b.t.Helper()
	id := uuid.New()
	done, err := b.TakeBack(b.t.Context(), id, task)
	if err != nil {
		b.t.Fatal(err)
	}
	if len(done.Worktrees) == 0 {
		if left, _ := filepath.Glob(filepath.Join(b.cfg.WorktreesDir, id.String())); len(left) != 0 {
			b.t.Errorf("%v is left", left)
		}
		return nil, done
	}
	made, err := b.store.CreateTaskWithOptions(b.t.Context(), store.TaskCreateOptions{ID: id, Prompt: "take it back", Work: done.Work, TakesBack: &task.ID})
	if err != nil {
		b.t.Fatal(err)
	}
	return made, done
}

// landTakenBack lets a task land that no agent has worked on.
func (b *bench) landTakenBack(task *store.Task) *store.Task {
	b.t.Helper()
	if err := b.store.AcceptUnstarted(b.t.Context(), task.ID, store.TriggerUser); err != nil {
		b.t.Fatal(err)
	}
	b.Land(task.ID)
	b.settle()
	return b.task(task)
}

// TestTakeBack undoes work of two commits. Later work stays, and so does what the
// person has not committed. It can be taken back in turn.
func TestTakeBack(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, nil)
	work := b.addWork("README.md", "changed\n")
	commit(t, work.WorktreePaths[repo], "new.txt", "new")
	work = b.land(work)
	wantDone(t, work)
	wantDone(t, b.land(b.addWork("later.txt", "later")))
	writeFile(t, filepath.Join(repo, "mine.txt"), "not committed")

	task, done := b.takeBack(work)
	if len(done.Conflicts) != 0 || done.Targets[repo] != "main" {
		t.Fatalf("taken back: %+v", done)
	}
	got := b.landTakenBack(task)
	wantDone(t, got)
	if readFile(filepath.Join(repo, "README.md")) != "start\n" || exists(filepath.Join(repo, "new.txt")) || !exists(filepath.Join(repo, "later.txt")) || !exists(filepath.Join(repo, "mine.txt")) {
		t.Errorf("the folder has %v", dirNames(t, repo))
	}
	if last := history(t, repo, "main"); !strings.HasPrefix(last[len(last)-1], `Revert "`) {
		t.Errorf("main has %q", last)
	}
	if len(b.launches()) != 0 {
		t.Error("an agent has run")
	}
	if again, _ := b.takeBack(work); again != nil {
		t.Error("it is taken back twice")
	}

	task, _ = b.takeBack(got)
	wantDone(t, b.landTakenBack(task))
	if readFile(filepath.Join(repo, "README.md")) != "changed\n" || !exists(filepath.Join(repo, "new.txt")) {
		t.Errorf("after both: %v", dirNames(t, repo))
	}
}

// TestTakeBack_Conflict takes work back of which one repository has later work on
// the same line. The other one is done, and the agent finds this one as it was.
func TestTakeBack_Conflict(t *testing.T) {
	t.Parallel()
	one, two := runner.NewRepo(t), runner.NewRepo(t)
	b := newBench(t, []string{one, two}, nil)
	work := b.addWork("README.md", "changed\n")
	commit(t, work.WorktreePaths[two], "README.md", "changed\n")
	work = b.land(work)
	wantDone(t, work)
	commit(t, two, "README.md", "changed again\n")

	task, done := b.takeBack(work)
	if len(done.Conflicts) != 1 || !slices.Equal(done.Conflicts[two], []string{"README.md"}) {
		t.Fatalf("the conflicts are %v", done.Conflicts)
	}
	for repo, want := range map[string]string{one: "start\n", two: "changed again\n"} {
		if got := readFile(filepath.Join(task.WorktreePaths[repo], "README.md")); got != want || git(t, task.WorktreePaths[repo], "status", "--porcelain") != "" {
			t.Errorf("%s: %q, want %q", repo, got, want)
		}
	}
}

// TestTakeBack_FromItsBranch takes work back while the repository has another branch
// checked out. The way back goes where the work is.
func TestTakeBack_FromItsBranch(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, nil)
	work := b.land(b.addWork("work.txt", "work"))
	git(t, repo, "switch", "-q", "-c", "other")
	commit(t, repo, "other.txt", "other")
	task, _ := b.takeBack(work)
	wantDone(t, b.landTakenBack(task))
	if got := git(t, repo, "ls-tree", "--name-only", "main"); got != "README.md" {
		t.Errorf("main has %q", got)
	}
	if !exists(filepath.Join(repo, "work.txt")) || !exists(filepath.Join(repo, "other.txt")) {
		t.Error("the other branch has changed")
	}
}

// TestTakeBack_OfAPull takes work back that GitHub has merged as one commit, while
// this computer does not have it yet. The way back is a pull request as well.
func TestTakeBack_OfAPull(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b, h := onHost(t, shipchoice.Shipping{Land: shipchoice.LandPull}, nil, repo)
	work := b.land(b.addWork("work.txt", "work"))
	h.merge(1, "squash")
	work = b.decided(work)
	wantDone(t, work)
	git(t, repo, "reset", "-q", "--hard", "HEAD~1")

	task, _ := b.takeBack(work)
	got := b.landTakenBack(task)
	wantOnHost(t, got, repo, 2)
	h.merge(2, "squash")
	wantDone(t, b.decided(got))
	if files := git(t, h.origins[repo], "ls-tree", "--name-only", "main"); files != "README.md" {
		t.Errorf("main of the remote has %q", files)
	}
}

// TestTakeBack_OfATaskThatLandedTwice takes back all of it. What others did in between
// stays. Where one part conflicts the agent gets the repository as it was.
func TestTakeBack_OfATaskThatLandedTwice(t *testing.T) {
	t.Parallel()
	for _, conflict := range []bool{false, true} {
		repo := runner.NewRepo(t)
		first, second := says("made it"), says("documented it")
		first.Files, second.Files = map[string]string{"find.go": "package store\n"}, map[string]string{"find.md": "# Find\n"}
		b := newBench(t, []string{repo}, among(rule{Match: "", Replies: []reply{first, second}}))
		task := b.land(b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Prompt: "find things"})))
		wantDone(t, task)
		name, want := "between.txt", "README.md\nbetween.txt"
		if conflict {
			name, want = "find.go", "README.md\nfind.go\nfind.md"
		}
		commit(t, repo, name, "of somebody else")
		task = b.land(b.tell(task, "and the docs"))
		wantDone(t, task)

		made, done := b.takeBack(task)
		if made == nil || (len(done.Conflicts) > 0) != conflict {
			t.Fatalf("taken back: %+v, want a conflict: %v", done, conflict)
		}
		if files := git(t, made.WorktreePaths[repo], "ls-tree", "--name-only", "HEAD"); files != want {
			t.Errorf("with a conflict %v, the files are %q, want %q", conflict, files, want)
		}
	}
}

// TestTakeBack_NothingThere asks for work whose commits are not on the branch.
func TestTakeBack_NothingThere(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, nil)
	work := b.land(b.addWork("work.txt", "work"))
	git(t, repo, "reset", "-q", "--hard", "HEAD~1")
	if task, _ := b.takeBack(work); task != nil {
		t.Errorf("there is a task for it: %+v", task)
	}
	if branches := git(t, repo, "branch", "--format=%(refname:short)"); branches != "main" {
		t.Errorf("the branches are %q", branches)
	}
}

// TestTakeBack_WhatGitHas takes back what git can: the changes to a folder without git stay, and
// so does all of it when the history was written anew and nobody has the commits any more.
func TestTakeBack_WhatGitHas(t *testing.T) {
	t.Parallel()
	repo, plain := runner.NewRepo(t), t.TempDir()
	writeFile(t, filepath.Join(plain, "notes.txt"), "before")
	b := newBench(t, []string{repo, plain}, among())
	work, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	commit(t, wt, "work.txt", "work")
	writeFile(t, filepath.Join(work.WorktreePaths[plain], "notes.txt"), "after")
	work = b.land(b.task(work))
	wantDone(t, work)

	task, done := b.takeBack(work)
	if len(done.Worktrees) != 1 || exists(filepath.Join(done.Worktrees[repo], "work.txt")) || readFile(filepath.Join(plain, "notes.txt")) != "after" {
		t.Errorf("taken back: %+v, and the notes have %q", done, readFile(filepath.Join(plain, "notes.txt")))
	}

	b.CleanupWorktrees(task.ID, task.WorktreePaths, task.BranchName)
	git(t, repo, "reset", "-q", "--hard", "HEAD~1")
	git(t, repo, "reflog", "expire", "--expire=now", "--all")
	git(t, repo, "gc", "-q", "--prune=now")
	if exec.Command("git", "-C", repo, "cat-file", "-e", work.CommitHashes[repo]).Run() == nil {
		t.Fatal("git still has the commit")
	}
	if again, done := b.takeBack(work); again != nil {
		t.Errorf("there is a task for work that is gone: %+v", done)
	}
}

func dirNames(t *testing.T, dir string) (names []string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}
