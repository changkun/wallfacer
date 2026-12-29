// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
)

// byAnother opens a pull request on the host that comes from no task.
func (h *host) byAnother(repo, branch string) github.Pull {
	h.t.Helper()
	dir := clone(h.t, h.origins[repo])
	git(h.t, dir, "switch", "-q", "-c", branch)
	commit(h.t, dir, "theirs.txt", "theirs")
	head := git(h.t, dir, "rev-parse", "HEAD")
	git(h.t, dir, "push", "-q", "origin", branch)
	git(h.t, h.origins[repo], "update-ref", "refs/pull/1/head", head)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.pulls = append(h.pulls, &hosted{origin: h.origins[repo], ID: "P1", Number: 1, Branch: branch, State: github.PullOpen, Head: head})
	return h.pulls[0].Pull
}

func (b *bench) takeOver(repo string, pull github.Pull) *store.Task {
	b.t.Helper()
	id := uuid.New()
	work, err := b.TakeOver(b.t.Context(), id, repo, "main", pull)
	if err != nil {
		b.t.Fatal(err)
	}
	task, err := b.store.CreateTaskWithOptions(b.t.Context(), store.TaskCreateOptions{ID: id, Prompt: "go on", Work: work})
	if err != nil {
		b.t.Fatal(err)
	}
	for _, status := range []store.TaskStatus{store.TaskStatusInProgress, store.TaskStatusWaiting} {
		if err := b.store.UpdateTaskStatus(b.t.Context(), task.ID, status); err != nil {
			b.t.Fatal(err)
		}
	}
	return b.task(task)
}

// TestTakeOver goes on with the pull request of somebody else, while the person has a
// branch with the same name. What the task adds is in that pull request, and no other
// one is opened.
func TestTakeOver(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b, h := onHost(t, pull, nil, repo)
	git(t, repo, "branch", "typo")
	before := git(t, repo, "rev-parse", "typo")
	task := b.takeOver(repo, h.byAnother(repo, "typo"))
	if !exists(filepath.Join(task.WorktreePaths[repo], "theirs.txt")) {
		t.Fatal("the task begins without their work")
	}
	commit(t, task.WorktreePaths[repo], "mine.txt", "mine")
	got := b.land(task)
	wantOnHost(t, got, repo, 1)
	if n := len(h.proposed()); n != 0 {
		t.Errorf("%d pull requests were opened", n)
	}
	if last := history(t, h.origins[repo], "typo"); len(last) != 3 || last[2] != "change mine.txt" {
		t.Errorf("the pull request has %q", last)
	}
	h.merge(1, "squash")
	got = b.decided(got)
	wantDone(t, got)
	if git(t, repo, "rev-parse", "typo") != before || git(t, repo, "branch", "--list", got.BranchName) != "" {
		t.Errorf("the branches are %q", git(t, repo, "branch"))
	}
}

// TestTakeOver_WhereWorkLandsOtherwise goes on with a pull request in a workspace that uses
// none. What the task adds is in it all the same, because its commits are those of others.
func TestTakeOver_WhereWorkLandsOtherwise(t *testing.T) {
	t.Parallel()
	for _, way := range []shipchoice.Land{shipchoice.LandHere, shipchoice.LandPush} {
		t.Run(string(way), func(t *testing.T) {
			t.Parallel()
			repo := runner.NewRepo(t)
			b, h := onHost(t, shipchoice.Shipping{Land: way}, nil, repo)
			task := b.takeOver(repo, h.byAnother(repo, "typo"))
			commit(t, task.WorktreePaths[repo], "mine.txt", "mine")
			wantOnHost(t, b.land(task), repo, 1)
			if files := git(t, h.origins[repo], "ls-tree", "--name-only", "typo"); files != "README.md\nmine.txt\ntheirs.txt" || exists(filepath.Join(repo, "theirs.txt")) {
				t.Errorf("the pull request has %q, or its work is here before it was merged", files)
			}
		})
	}
}

// TestTakeOver_OthersGoOnAsWell has somebody push to the pull request while the task
// works on it.
func TestTakeOver_OthersGoOnAsWell(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b, h := onHost(t, pull, nil, repo)
	task := b.takeOver(repo, h.byAnother(repo, "typo"))
	commit(t, task.WorktreePaths[repo], "mine.txt", "mine")
	dir := clone(t, h.origins[repo])
	git(t, dir, "switch", "-q", "typo")
	commit(t, dir, "more.txt", "more")
	git(t, dir, "push", "-q", "origin", "typo")
	wantOnHost(t, b.land(task), repo, 1)
	if files := git(t, h.origins[repo], "ls-tree", "--name-only", "typo"); files != "README.md\nmine.txt\nmore.txt\ntheirs.txt" {
		t.Errorf("the pull request has %q", files)
	}
}

// TestTakeOver_AnotherPullForTheBranch closes the pull request. Accepted again, the
// work gets another one from the same branch.
func TestTakeOver_AnotherPullForTheBranch(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b, h := onHost(t, pull, nil, repo)
	task := b.takeOver(repo, h.byAnother(repo, "typo"))
	commit(t, task.WorktreePaths[repo], "mine.txt", "mine")
	got := b.land(task)
	h.set(1, github.PullClosed)
	got = b.decided(got)
	wantStop(t, got, store.ProblemClosed, "#1")
	got = b.land(got)
	wantOnHost(t, got, repo, 2)
	if all := h.proposed(); len(all) != 1 || all[0].Branch != "typo" || got.Pulls[repo].Branch != "typo" {
		t.Errorf("opened %+v, stored %+v", all, got.Pulls[repo])
	}
}

// TestTakeOver_NotThere has nothing left of a pull request that cannot be taken over.
func TestTakeOver_NotThere(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b, h := onHost(t, pull, nil, repo)
	h.byAnother(repo, "typo")
	deleted := github.Pull{ID: "P7", Number: 7, Branch: "gone", Head: strings.Repeat("7", 40)}
	if work, err := b.TakeOver(t.Context(), uuid.New(), repo, "main", deleted); err == nil || work.Branch != "" {
		t.Errorf("%+v, %v", work, err)
	}
	if refs := git(t, repo, "for-each-ref", "refs/wallfacer"); refs != "" {
		t.Errorf("a working copy is left:\n%s", refs)
	}
}
