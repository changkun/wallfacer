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

// publish gives the repository a remote that has its main branch, and returns the
// bare repository that this is.
func publish(t *testing.T, repo string) (origin string) {
	t.Helper()
	origin = t.TempDir()
	git(t, origin, "init", "-q", "--bare", "-b", "main")
	git(t, repo, "remote", "add", "origin", origin)
	git(t, repo, "push", "-q", "-u", "origin", "main")
	return origin
}

// clone returns the working copy that somebody else has of the remote.
func clone(t *testing.T, origin string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "clone")
	git(t, origin, "clone", "-q", origin, dir)
	git(t, dir, "config", "user.name", "Other")
	git(t, dir, "config", "user.email", "other@example.com")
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
	if got, err := runner.Target(task, repo); got != "main" || err != nil {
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

// TestEdge_ATaskOfAnEarlierVersion checks work without a stored target. It gets the
// branch of its first landing, and keeps it when that has to be tried again.
func TestEdge_ATaskOfAnEarlierVersion(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := ships(t, shipchoice.Shipping{Land: shipchoice.LandHere, Check: testrepo.Command(t, repo, "no-such-program-here")}, nil, repo)
	task := b.addWork("work.txt", "edit")
	if err := b.store.SetTargets(t.Context(), task.ID, map[string]string{repo: ""}); err != nil {
		t.Fatal(err)
	}
	got := b.land(task)
	wantStop(t, got, store.ProblemCheck, "could not run")
	if got.Targets[repo] != "main" {
		t.Errorf("the target is %q, want main", got.Targets[repo])
	}
	git(t, repo, "switch", "-q", "-c", "other")
	b.choose(shipchoice.Shipping{Land: shipchoice.LandHere})
	wantDone(t, b.land(got))
	if last := history(t, repo, "main"); last[len(last)-1] != "change work.txt" {
		t.Errorf("main has %q", last)
	}
}

// TestEdge_BehindTheRemote checks which side counts: work that lands on this
// computer is behind the local branch only, work that is pushed behind both.
func TestEdge_BehindTheRemote(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	origin := publish(t, repo)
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
