// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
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
			h := &host{t: t, origins: map[string]string{repo: publish(t, repo)}}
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
	h := &host{t: t, origins: map[string]string{repo: publish(t, repo)}}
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
