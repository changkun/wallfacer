// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/linear/lineartest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// inLinear is an issue of Linear that is closed when the work lands.
func inLinear(name string) store.About {
	team, _, _ := strings.Cut(name, "-")
	return store.About{Kind: store.AboutIssue, Tracker: store.TrackerLinear, Source: team, ID: name, Title: "The wrong week", Closes: true}
}

// landed puts a task on the board whose work is a commit that has landed on a branch.
func (a *api) landed(t *testing.T, about store.About, repo, branch, commit string) uuid.UUID {
	t.Helper()
	task, err := a.s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "repair it", About: &about})
	must(t, err)
	must(t, a.s.SetTargets(t.Context(), task.ID, map[string]string{repo: branch}))
	a.landAgain(t, task.ID, repo, commit)
	return task.ID
}

func (a *api) landAgain(t *testing.T, id uuid.UUID, repo, commit string) {
	t.Helper()
	must(t, a.s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusCommitting))
	must(t, a.s.LandedIn(t.Context(), id, repo, store.LandedCommits{Tip: commit}))
	must(t, a.s.Landed(t.Context(), id, store.Following{}))
}

// looksForIssues starts the automation and returns when it has looked at every task that
// there was. The tasks are looked at in the order in which they were made.
func (a *api) looksForIssues(t *testing.T, there *lineartest.Server, repo, commit string) {
	t.Helper()
	there.Add(lineartest.Issue{Name: "LAST-1"})
	last := a.landed(t, inLinear("LAST-1"), repo, "main", commit)
	a.automate(t)
	waittest.For(t, waitLimit, func() bool { return a.task(t, last).IssueOutcome != nil })
}

func TestCloseIssues(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		about  func(*store.About)
		branch string // that the work landed on, main when it is empty
		here   bool   // nobody else has the work
		was    string // the state of the issue before
		state  string // and after
		asked  int
		says   string // in the history of the task
	}{
		"others have the work": {state: "completed", asked: 2, says: "The issue ENG-7 was closed"},
		"it is closed already": {was: "canceled", state: "canceled", asked: 1, says: "The issue ENG-7 was closed"},
		"only this computer":   {here: true, state: "started"},
		"on another branch":    {branch: "release", state: "started"},
		"it is to stay open":   {about: func(a *store.About) { a.Closes = false }, state: "started"},
		"it is on GitHub":      {about: func(a *store.About) { a.Tracker, a.Source, a.ID = "", "o/r", "7" }, state: "started"},
		"the task is an error": {about: func(a *store.About) { a.Kind = store.AboutError }, state: "started"},
		"Linear does not know it": {about: func(a *store.About) { a.ID = "ENG-8" }, state: "started", asked: 1,
			says: "The issue ENG-8 was not closed. The issue or team was not found in Linear"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo, _ := newClone(t)
			sent := testrepo.Tip(t, repo, "HEAD")
			setIdentity(t, repo)
			commitFile(t, repo, "later.txt", "later")
			kept := testrepo.Tip(t, repo, "HEAD")

			a, there := newManagedAPI(t, repo), lineartest.New(t, "ENG", "LAST")
			repo = a.folders(t)[0]
			a.connectLinear(t, there)
			there.Asked()
			there.Add(lineartest.Issue{Name: "ENG-7", State: c.was})
			about, branch, commit := inLinear("ENG-7"), "main", sent
			if c.about != nil {
				c.about(&about)
			}
			if c.branch != "" {
				branch = c.branch
			}
			if c.here {
				commit = kept
			}
			id := a.landed(t, about, repo, branch, commit)
			a.looksForIssues(t, there, repo, sent)

			if got := there.State("ENG-7"); got != c.state {
				t.Errorf("the issue is %q, want %q", got, c.state)
			}
			if asked := there.Asked(); len(asked) != c.asked+2 {
				t.Errorf("Linear was asked %v, want %d questions for the issue", asked, c.asked)
			}
			outcome := a.task(t, id).IssueOutcome
			if (outcome != nil) != (c.says != "") {
				t.Errorf("the outcome is %+v", outcome)
			}
			if c.says != "" && !a.hasEvent(t, id, store.EventTypeSystem, c.says) {
				t.Errorf("the history does not say %q", c.says)
			}
		})
	}
}

// What Linear could not hear is said again by the next server. What it has heard is not.
func TestCloseIssues_AfterLinearWasAway(t *testing.T) {
	t.Parallel()
	for name, away := range map[string]lineartest.Refusal{"unavailable": lineartest.Unavailable, "too many requests": lineartest.TooMany} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo, _ := newClone(t)
			sent := testrepo.Tip(t, repo, "HEAD")
			a, there := newManagedAPI(t, repo), lineartest.New(t, "ENG", "LAST")
			repo = a.folders(t)[0]
			a.connectLinear(t, there)
			there.Add(lineartest.Issue{Name: "ENG-7"})
			there.Refuse("issueUpdate", away)
			id := a.landed(t, inLinear("ENG-7"), repo, "main", sent)
			a.automate(t)
			waittest.For(t, waitLimit, func() bool { return slices.Contains(there.Asked(), "issueUpdate") })

			a = a.restart(t)
			a.openStore(t)
			if task := a.task(t, id); task.IssueOutcome != nil || !task.LeavesIssueOpen() {
				t.Errorf("the outcome is %+v before Linear has heard it", task.IssueOutcome)
			}
			there.Refuse("issueUpdate", lineartest.Refusal{})
			a.connectLinear(t, there)
			a.automate(t)
			waittest.For(t, waitLimit, func() bool { return a.task(t, id).IssueOutcome != nil })
			if there.State("ENG-7") != "completed" || a.task(t, id).IssueOutcome.Problem != "" {
				t.Errorf("the issue is %s and the outcome %+v", there.State("ENG-7"), a.task(t, id).IssueOutcome)
			}

			// A person opens it again, which the third server leaves as it is.
			there.Set(lineartest.Issue{Name: "ENG-7"})
			a = a.restart(t)
			a.openStore(t)
			a.connectLinear(t, there)
			a.looksForIssues(t, there, repo, sent)
			if got := there.State("ENG-7"); got != "started" {
				t.Errorf("the issue was closed again: %s", got)
			}

			// More work on it is another landing.
			must(t, a.s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusInProgress))
			a.landAgain(t, id, repo, sent)
			a = a.restart(t)
			a.openStore(t)
			a.connectLinear(t, there)
			a.automate(t)
			waittest.For(t, waitLimit, func() bool { return there.State("ENG-7") == "completed" })
		})
	}
}

// A refusal that stays is said once, and the person closes the issue by hand.
func TestCloseIssues_RefusedForGood(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		field string
		how   lineartest.Refusal
		alone bool // nobody is connected
		says  string
	}{
		"a key that only reads":  {field: "issueUpdate", how: lineartest.Forbidden, says: "The Linear API key needs read and write access."},
		"a key that has ended":   {how: lineartest.WrongKey, says: "Linear rejected the saved API key. Enter a new one in Settings › Connections."},
		"no key":                 {alone: true, says: "Linear is not connected. Connect it in Settings › Connections."},
		"a change that is wrong": {field: "issueUpdate", how: lineartest.Refusal{Status: 200, Type: "invalid input", Code: "INPUT_ERROR"}, says: "Linear rejected the request."},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo, _ := newClone(t)
			sent := testrepo.Tip(t, repo, "HEAD")
			a, there := newManagedAPI(t, repo), lineartest.New(t, "ENG")
			repo = a.folders(t)[0]
			if c.alone {
				a.reachLinear(there)
			} else {
				a.connectLinear(t, there)
			}
			there.Add(lineartest.Issue{Name: "ENG-7"})
			there.Refuse(c.field, c.how)
			id := a.landed(t, inLinear("ENG-7"), repo, "main", sent)
			a.automate(t)
			waittest.For(t, waitLimit, func() bool { return a.task(t, id).IssueOutcome != nil })
			if got := a.task(t, id).IssueOutcome.Problem; got != c.says {
				t.Errorf("the task says %q, want %q", got, c.says)
			}
			waittest.For(t, waitLimit, func() bool {
				return a.hasEvent(t, id, store.EventTypeSystem, "The issue ENG-7 was not closed. "+c.says)
			})
			if got := there.State("ENG-7"); got != "started" {
				t.Errorf("the issue is %s", got)
			}
		})
	}
}
