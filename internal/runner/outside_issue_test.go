// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// addWorkFor is a task for an issue that waits, with one commit.
func (b *bench) addWorkFor(about store.About) *store.Task {
	b.t.Helper()
	task, wt := b.withWorktrees(b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{About: &about}), store.TaskStatusWaiting)
	commit(b.t, wt, "work.txt", "work")
	return task
}

// issueIn is an issue of the repository that a folder has on the host.
func issueIn(folder string) store.About {
	return store.About{Kind: store.AboutIssue, Source: "/" + folder, ID: "12", Title: "The wrong week", Closes: true}
}

const closing = "#12"

func TestLanding_NamesTheIssueThatItCloses(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		ships shipchoice.Shipping
		about func(*store.About)
		on    string // the branch that the person has checked out
		want  bool
	}{
		"by a push":             {ships: push, want: true},
		"on this computer":      {ships: shipchoice.Shipping{Land: shipchoice.LandHere}, want: true},
		"on another branch":     {ships: push, on: "release"},
		"of another repository": {ships: push, about: func(a *store.About) { a.Source = "octo/other" }},
		"which is to stay open": {ships: push, about: func(a *store.About) { a.Closes = false }},
		"an error and no issue": {ships: push, about: func(a *store.About) { a.Kind = store.AboutError }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := runner.NewRepo(t)
			about, on := issueIn(repo), "main"
			if c.about != nil {
				c.about(&about)
			}
			h := &host{t: t, origins: map[string]string{repo: testrepo.Publish(t, repo)}}
			if c.on != "" {
				on = c.on
				git(t, repo, "checkout", "-q", "-b", on)
				git(t, repo, "push", "-q", "-u", "origin", on)
			}
			b := serverIn(t, shipsFrom(t, c.ships, repo), nil, h.serve)
			got := b.land(b.addWorkFor(about))
			wantDone(t, got)
			if tip := git(t, repo, "rev-parse", on); got.CommitHashes[repo] != tip {
				t.Errorf("on record is %s, and %s is at %s", got.CommitHashes[repo], on, tip)
			}
			want := "change work.txt"
			if c.want {
				want += "\n\nCloses /" + repo + closing
			}
			if said := git(t, repo, "log", "-1", "--format=%B", on); said != want {
				t.Errorf("the commit says %q, want %q", said, want)
			}
			if git(t, repo, "show", on+":work.txt") != "work" {
				t.Error("the work is not there")
			}
		})
	}
}

// An agent that knows the way of the host can have said it.
func TestLanding_NamesTheIssueOnce(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	h := &host{t: t, origins: map[string]string{repo: testrepo.Publish(t, repo)}}
	b := serverIn(t, shipsFrom(t, push, repo), nil, h.serve)
	task := b.addWorkFor(issueIn(repo))
	wt := task.WorktreePaths[repo]
	git(t, wt, "commit", "-q", "--amend", "-m", "The right week\n\nCloses /"+repo+closing)
	commit(t, wt, "more.txt", "more")
	wantDone(t, b.land(task))
	if said := git(t, repo, "log", "--format=%B", "main"); strings.Count(said, closing) != 1 {
		t.Errorf("the commits say:\n%s", said)
	}
}

func TestPull_NamesTheIssueThatItCloses(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b, h := onHost(t, pull, nil, repo)
	got := b.land(b.addWorkFor(issueIn(repo)))
	wantOnHost(t, got, repo, 1)
	if text := h.proposed()[0].Text; text != "Closes /"+repo+closing {
		t.Errorf("the pull request says %q", text)
	}
	if said := git(t, h.origins[repo], "log", "-1", "--format=%B", got.BranchName); strings.Contains(said, closing) {
		t.Errorf("the commit says it as well, %q", said)
	}
}

// An issue whose tracker does not read the commits is closed when others have the work on the
// default branch, whichever way it went.
func TestLanding_IsOnTheDefaultBranches(t *testing.T) {
	t.Parallel()
	is := func(t *testing.T, task *store.Task, want bool, when string) {
		t.Helper()
		if got := shipping.IsOnDefaultBranches(t.Context(), computer.New(), task); got != want {
			t.Errorf("%s, others have it: %v", when, got)
		}
	}
	t.Run("by a push", func(t *testing.T) {
		t.Parallel()
		repo := runner.NewRepo(t)
		b, _ := onHost(t, push, nil, repo)
		task := b.addWork("work.txt", "work")
		is(t, task, false, "before it lands")
		is(t, b.land(task), true, "after the push")
	})
	t.Run("by a pull request", func(t *testing.T) {
		t.Parallel()
		repo, unchanged := runner.NewRepo(t), runner.NewRepo(t)
		b, h := onHost(t, pull, nil, repo, unchanged)
		task := b.land(b.addWork("work.txt", "work"))
		is(t, task, false, "while the pull request is open")
		h.merge(1, "squash")
		task = b.decided(task)
		wantDone(t, task)
		is(t, task, true, "after the merge")
	})
	t.Run("on this computer", func(t *testing.T) {
		t.Parallel()
		repo := runner.NewRepo(t)
		b, _ := onHost(t, shipchoice.Shipping{Land: shipchoice.LandHere}, nil, repo)
		task := b.land(b.addWork("work.txt", "work"))
		wantDone(t, task)
		is(t, task, false, "before the branch is pushed")
		git(t, repo, "push", "-q", "origin", "main")
		is(t, task, true, "after the branch was pushed")
	})
	t.Run("on another branch", func(t *testing.T) {
		t.Parallel()
		repo := runner.NewRepo(t)
		b, _ := onHost(t, push, nil, repo)
		git(t, repo, "checkout", "-q", "-b", "release")
		git(t, repo, "push", "-q", "-u", "origin", "release")
		task := b.land(b.addWork("work.txt", "work"))
		wantDone(t, task)
		is(t, task, false, "on the branch of a release")
	})
	t.Run("in several repositories", func(t *testing.T) {
		t.Parallel()
		one, two := runner.NewRepo(t), runner.NewRepo(t)
		b, _ := onHost(t, shipchoice.Shipping{Land: shipchoice.LandHere}, nil, one, two)
		task := b.addWork("work.txt", "work")
		commit(t, task.WorktreePaths[two], "work.txt", "work")
		task = b.land(task)
		git(t, one, "push", "-q", "origin", "main")
		is(t, task, false, "with one of the branches pushed")
		git(t, two, "push", "-q", "origin", "main")
		is(t, task, true, "with both of them pushed")
	})
	t.Run("without a remote", func(t *testing.T) {
		t.Parallel()
		repo := runner.NewRepo(t)
		b := serverIn(t, shipsFrom(t, shipchoice.Shipping{Land: shipchoice.LandHere}, repo), nil)
		task := b.land(b.addWork("work.txt", "work"))
		wantDone(t, task)
		is(t, task, false, "in a repository without a remote")
	})
}
