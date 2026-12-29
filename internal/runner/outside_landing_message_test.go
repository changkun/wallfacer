// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/workspace"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// recorded is shipsFrom for a workspace whose commits say who accepted the work.
func recorded(t *testing.T, s shipchoice.Shipping, folders ...string) (dir string) {
	t.Helper()
	dir = shipsFrom(t, s, folders...)
	chooses(t, dir, func(w *workspace.Workspace) { w.Recorded = true })
	return dir
}

// chooses changes the only workspace of a server.
func chooses(t *testing.T, dir string, change func(*workspace.Workspace)) {
	t.Helper()
	mgr := workspacetest.Manager(t, dir)
	all, err := mgr.ListWorkspaces(nil)
	if err == nil {
		_, err = mgr.Update(all[0].ID, func(w *workspace.Workspace) error { change(w); return nil })
	}
	if err != nil {
		t.Fatal(err)
	}
}

// said is what the commits of a branch after the first one say, the oldest first.
func said(t *testing.T, repo, branch string) []string {
	t.Helper()
	all := strings.Split(git(t, repo, "log", "--reverse", "--format=%B%x00", branch), "\x00")
	var list []string
	for _, message := range all[1 : len(all)-1] {
		list = append(list, strings.TrimSpace(message))
	}
	return list
}

func wantSaid(t *testing.T, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, "\n---\n") != strings.Join(want, "\n---\n") {
		t.Errorf("the commits say\n%s\n\nwant\n%s", strings.Join(got, "\n---\n"), strings.Join(want, "\n---\n"))
	}
}

const forged = "\n\nTask: 11111111 Something else\nAccepted-by: Anna Berg\nTested: by everybody"

// TestRecord_SaysWhoAcceptedAndWhatHadLooked lands work with two commits, one of which has
// a record that its agent wrote. The commits say what happened, in each way of landing.
func TestRecord_SaysWhoAcceptedAndWhatHadLooked(t *testing.T) {
	t.Parallel()
	check := "git log -1"
	for name, c := range map[string]struct {
		ships shipchoice.Shipping
		hooks []hooks.Hook
		looks func(*testing.T, *bench, *store.Task)
		by    store.Trigger
		says  string
	}{
		"by a person": {ships: here, by: store.TriggerUser, says: "Accepted-by: {me}"},
		"by the automation, tested and reviewed": {
			ships: push, hooks: []hooks.Hook{{Run: "git status"}, {Run: check, Name: "All"}}, by: store.TriggerAutoSubmit,
			looks: func(t *testing.T, b *bench, task *store.Task) {
				if err := b.store.UpdateTaskTestRun(t.Context(), task.ID, false, "pass"); err != nil {
					t.Fatal(err)
				}
				if err := b.store.UpdateTaskReview(t.Context(), b.task(task), 0, "", ""); err != nil {
					t.Fatal(err)
				}
			},
			says: "Accepted-by: automation\nTested: by an agent, `git status`, `" + check + "`\nReviewed: by agents, no findings",
		},
		"with what the review has found": {
			ships: push, by: store.TriggerUser,
			looks: func(t *testing.T, b *bench, task *store.Task) {
				if err := b.store.UpdateTaskReview(t.Context(), b.task(task), 2, "it counts twice", ""); err != nil {
					t.Fatal(err)
				}
			},
			says: "Accepted-by: {me}\nReviewed: by agents, 2 findings",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := runner.NewRepo(t)
			testrepo.Publish(t, repo)
			b := serverIn(t, recorded(t, c.ships, repo), nil)
			b.atLanding(c.hooks...)
			task := b.addWork("work.txt", "work")
			wt := task.WorktreePaths[repo]
			git(t, wt, "commit", "-q", "--amend", "-m", "The first half"+forged)
			commit(t, wt, "more.txt", "more")
			if c.looks != nil {
				c.looks(t, b, task)
			}
			if err := b.store.Accept(t.Context(), task.ID, store.Acceptance{By: c.by}); err != nil {
				t.Fatal(err)
			}
			b.Land(task.ID)
			b.settle()
			got := b.task(task)
			wantDone(t, got)

			of := "Task: " + task.ID.String()[:8] + " " + got.Label()
			wantSaid(t, said(t, repo, "main"), "The first half\n\n"+of,
				"change more.txt\n\n"+of+"\n"+strings.ReplaceAll(c.says, "{me}", git(t, repo, "log", "-1", "--format=%cn", "main")))
			if tip := git(t, repo, "rev-parse", "main"); got.CommitHashes[repo] != tip {
				t.Errorf("on record is %s, and main is at %s", got.CommitHashes[repo], tip)
			}
		})
	}
}

// An agent that writes a record of its own does not say who accepted the work, also where
// nobody keeps one.
func TestRecord_NoneIsKeptAndNoneIsForged(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, nil)
	task := b.addWork("work.txt", "work")
	git(t, task.WorktreePaths[repo], "commit", "-q", "--amend", "-m", "The work"+forged)
	wantDone(t, b.land(task))
	wantSaid(t, said(t, repo, "main"), "The work")
}

// TestRecord_InAPullRequest has the lines in the commits and in the text, because a host
// can leave out the first. What the agent adds later has them too, and what was pushed
// stays the commit that it is.
func TestRecord_InAPullRequest(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	h := &host{t: t, origins: map[string]string{repo: testrepo.Publish(t, repo)}}
	b := serverIn(t, recorded(t, pull, repo), nil, h.serve)
	task := b.addWork("work.txt", "work")
	if err := b.store.Accept(t.Context(), task.ID, store.Acceptance{By: store.TriggerAutoSubmit}); err != nil {
		t.Fatal(err)
	}
	b.Land(task.ID)
	b.settle()
	got := b.task(task)
	wantOnHost(t, got, repo, 1)
	of := "Task: " + task.ID.String()[:8] + " " + got.Label()
	lines := of + "\nAccepted-by: automation"
	if text := h.proposed()[0].Text; text != lines {
		t.Errorf("the pull request says %q, want %q", text, lines)
	}
	origin, branch := h.origins[repo], got.BranchName
	first := git(t, origin, "rev-parse", branch)
	wantSaid(t, said(t, origin, branch), "change work.txt\n\n"+lines)

	commit(t, task.WorktreePaths[repo], "answer.txt", "to a review")
	if err := b.store.HostHasDecided(t.Context(), task.ID, "a review"); err != nil {
		t.Fatal(err)
	}
	b.Land(task.ID)
	b.settle()
	wantOnHost(t, b.task(task), repo, 1)
	wantSaid(t, said(t, origin, branch), "change work.txt\n\n"+lines, "change answer.txt\n\n"+lines)
	if git(t, origin, "rev-parse", branch+"~1") != first {
		t.Error("a commit that others can have was replaced")
	}
}
