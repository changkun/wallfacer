// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// clone returns the working copy that somebody else has of the remote.
func clone(t *testing.T, origin string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "clone")
	git(t, origin, "clone", "-q", "-c", "user.name=Other", "-c", "user.email=other@example.com", origin, dir)
	return dir
}

// TestEdge_ThePersonSwitchesTheBranch checks that a task belongs to the branch
// it began from: a person who checks out another one changes neither what the
// task is compared with nor which commits are its own.
func TestEdge_ThePersonSwitchesTheBranch(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, nil)
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	commit(t, wt, "work.txt", "of the task")

	git(t, repo, "switch", "-q", "--orphan", "other")
	commit(t, repo, "other.txt", "of another history")
	if got, err := runner.Target(t.Context(), task, repo); got != "main" || err != nil {
		t.Errorf("the target is %q (%v), want main", got, err)
	}
	if n, err := runner.Behind(t.Context(), task, repo, shipchoice.LandHere); n != 0 || err != nil {
		t.Errorf("behind by %d (%v), want 0", n, err)
	}
	if commits, err := runner.TaskCommits(t.Context(), b.store, task.ID); len(commits) != 1 || err != nil {
		t.Errorf("the task has %d commits (%v), want its own", len(commits), err)
	}

	git(t, repo, "switch", "-q", "main")
	commit(t, repo, "main.txt", "of main")
	git(t, repo, "switch", "-q", "other")
	if n, err := runner.Behind(t.Context(), task, repo, shipchoice.LandHere); n != 1 || err != nil {
		t.Errorf("behind by %d (%v), want 1", n, err)
	}
}

// TestEdge_TheTargetIsGoneAndNothingIsCommitted checks that a task without a commit of its own has
// none whatever became of the branch that it began from.
func TestEdge_TheTargetIsGoneAndNothingIsCommitted(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, nil)
	task, _ := b.addWorktreeTask(store.TaskStatusWaiting)
	git(t, repo, "branch", "-m", "main", "trunk")
	if commits, err := runner.TaskCommits(t.Context(), b.store, task.ID); len(commits) != 0 || err != nil {
		t.Errorf("the task has %d commits (%v), want none", len(commits), err)
	}
}

// TestEdge_ANewStartHasTheBranchOfToday checks a task that runs from its first
// turn again after its worktree and its branch are gone.
func TestEdge_ANewStartHasTheBranchOfToday(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, taskRules(says("done")))
	task, _ := b.addWorktreeTask(store.TaskStatusInProgress)
	b.CleanupWorktrees(task.ID, task.WorktreePaths, task.BranchName)
	git(t, repo, "switch", "-q", "-c", "next")
	if got := b.run(task).Targets[repo]; got != "next" {
		t.Errorf("the target is %q, want next", got)
	}
}

// TestEdge_BehindTheRemote checks which side counts: work that lands on this
// computer is behind the local branch only, work that is pushed behind both.
func TestEdge_BehindTheRemote(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	origin := testrepo.Publish(t, repo)
	b := newBench(t, []string{repo}, nil)
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	commit(t, wt, "work.txt", "of the task")

	other := clone(t, origin)
	commit(t, other, "theirs.txt", "of somebody else")
	git(t, other, "push", "-q", "origin", "HEAD:main")
	git(t, repo, "fetch", "-q")
	commit(t, repo, "mine.txt", "of the person")
	for land, want := range map[shipchoice.Land]int{shipchoice.LandHere: 1, shipchoice.LandPush: 2} {
		if n, err := runner.Behind(t.Context(), task, repo, land); n != want || err != nil {
			t.Errorf("%s: behind by %d (%v), want %d", land, n, err, want)
		}
	}
	// What came in from the remote is not the work of the task.
	git(t, wt, "rebase", "-q", "origin/main")
	if commits, err := runner.TaskCommits(t.Context(), b.store, task.ID); len(commits) != 1 || err != nil {
		t.Errorf("the task has %d commits (%v), want its own", len(commits), err)
	}
}

// TestEdge_WorkWhoseTargetIsGone has a person delete the branch that a task works for, while the
// task still has something to do. Its agent goes on, its work can be tested, and its commits are
// those since it has begun.
func TestEdge_WorkWhoseTargetIsGone(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	git(t, repo, "switch", "-q", "-c", "feature")
	b := newBench(t, []string{repo}, among(rule{Match: "make it better", Replies: []reply{says("better")}}, rule{Match: "", Replies: []reply{says("It works.\n\nPASS")}}))
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	commit(t, wt, "work.txt", "work")
	git(t, repo, "switch", "-q", "main")
	git(t, repo, "branch", "-q", "-D", "feature")
	if got := b.tell(task, "make it better"); got.Status != store.TaskStatusWaiting || text(got.Result) != "better" {
		t.Errorf("the task is %s with %q: %s", got.Status, text(got.Result), b.events(task, store.EventTypeError))
	}
	b.again(task)
	if err := b.store.UpdateTaskTestRun(t.Context(), task.ID, true, ""); err != nil {
		t.Fatal(err)
	}
	if got := b.test(task, "does it work?"); got.LastTestResult != "pass" {
		t.Errorf("the verdict is %q, and the task is %s", got.LastTestResult, got.Status)
	}
	if commits, err := runner.TaskCommits(t.Context(), b.store, task.ID); len(commits) != 1 || err != nil {
		t.Errorf("the task has %+v (%v), want its commit", commits, err)
	}
}
