// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/automation"
	"latere.ai/x/wallfacer/internal/linear/lineartest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// asked is an issue with the label "agent", which a person has set.
func asked(name string) lineartest.Issue {
	return lineartest.Issue{
		Name: name, Title: name + " is wrong", Text: "Repair " + name, Author: "bob",
		Labels: []lineartest.Label{{Name: "Agent", By: "mara", At: time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)}},
	}
}

// chooses changes what is done with a source.
func (a *api) chooses(t *testing.T, source, choice string) {
	t.Helper()
	wantReply(t, a.do(http.MethodPut, "/inbox-sources/"+source, choice), http.StatusOK, "")
}

// looksForLabelled has the issues with the label come to the Inbox, once. No agent reads them as
// long as the automation is not started.
func (a *api) looksForLabelled(t *testing.T) {
	t.Helper()
	a.chooses(t, "linear", `{"label":"agent"}`)
	a.settle(t)
}

// kept returns what the workspace remembers of events.
func (a *api) kept(t *testing.T) *automation.Book {
	t.Helper()
	opened, leave, err := a.m.Open(a.ws)
	must(t, err)
	defer leave()
	return automation.Open(filepath.Join(a.m.DataDir, opened.Key))
}

// wantEvents compares the issues or errors that wait for a decision.
func (a *api) wantEvents(t *testing.T, want ...string) map[string]automation.Event {
	t.Helper()
	events, err := a.kept(t).Events()
	must(t, err)
	var got []string
	for _, e := range events {
		got = append(got, e.About.ID)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("the events are %q, want %q", got, want)
	}
	return events
}

func TestInboxIssues_SetsUpASource(t *testing.T) {
	t.Parallel()
	a, there := newManagedAPI(t, t.TempDir()), lineartest.New(t, "ENG", "OPS")
	a.reachLinear(there)
	wantReply(t, a.do(http.MethodGet, "/inbox-sources", ""), http.StatusOK,
		`{"sources":[{"id":"linear","takes":"off","label":"","places":[],"connected":false,"problem":""},{"id":"errors","takes":"off","label":"","places":[],"connected":false,"problem":""}],"held_by":""}`)
	a.connectLinear(t, there)
	there.Set(asked("ENG-1"), lineartest.Issue{Name: "ENG-2"})

	for _, c := range []struct {
		source, body, code string
		status             int
	}{
		{"linear", `{"takes":"ask"}`, "issue_label_missing", http.StatusUnprocessableEntity},
		{"linear", `{"takes":"create","label":" "}`, "issue_label_missing", http.StatusUnprocessableEntity},
		{"linear", `{"label":"agn"}`, "issue_label_unknown", http.StatusUnprocessableEntity},
		{"linear", `{"takes":"often"}`, "inbox_choice_invalid", http.StatusUnprocessableEntity},
		{"jira", `{"takes":"off"}`, "inbox_source_not_found", http.StatusNotFound},
	} {
		wantReply(t, a.do(http.MethodPut, "/inbox-sources/"+c.source, c.body), c.status, c.code)
	}
	a.settle(t)
	a.wantEvents(t)

	// The first label is the beginning, and nothing becomes a task without the person.
	wantReply(t, a.do(http.MethodPut, "/inbox-sources/linear", `{"label":" agent "}`), http.StatusOK, `"takes":"ask","label":"agent"`)
	a.settle(t)
	events := a.wantEvents(t, "ENG-1")
	e := events["issue linear eng eng-1"]
	if !strings.Contains(e.Prompt, "Repair ENG-1") || !e.About.Closes || e.About.Source != "ENG" || e.IsRead() {
		t.Errorf("the event is %+v", e)
	}
	if n := len(a.s.ListTasks(t.Context(), true)); n != 0 {
		t.Errorf("there are %d tasks", n)
	}

	// Another label keeps the choice, and none ends it.
	a.chooses(t, "linear", `{"takes":"create"}`)
	a.settle(t)
	wantReply(t, a.do(http.MethodPut, "/inbox-sources/linear", `{"label":"Agent"}`), http.StatusOK, `"takes":"create","label":"Agent"`)
	a.settle(t)
	next := a.restart(t)
	next.openStore(t)
	next.connectLinear(t, there)
	wantReply(t, next.do(http.MethodGet, "/inbox-sources", ""), http.StatusOK, `"takes":"create","label":"Agent"`)
	wantReply(t, next.do(http.MethodPut, "/inbox-sources/linear", `{"label":""}`), http.StatusOK, `"takes":"off","label":""`)
	next.settle(t)
	next.wantEvents(t)
}

// Off takes away what waits, and keeps the label for the next time.
func TestInboxIssues_Off(t *testing.T) {
	t.Parallel()
	a, there := newManagedAPI(t, t.TempDir()), lineartest.New(t, "ENG")
	a.connectLinear(t, there)
	there.Set(asked("ENG-1"))
	a.looksForLabelled(t)
	a.wantEvents(t, "ENG-1")
	wantReply(t, a.do(http.MethodPut, "/inbox-sources/linear", `{"takes":"off"}`), http.StatusOK, `"takes":"off","label":"agent"`)
	a.wantEvents(t)
	a.chooses(t, "linear", `{"takes":"ask"}`)
	a.settle(t)
	a.wantEvents(t, "ENG-1")
}

// An issue that is closed, has the label no more or is for somebody else needs no decision, and
// one with another text is read again.
func TestInboxIssues_FollowsTheTracker(t *testing.T) {
	t.Parallel()
	a, there := newManagedAPI(t, t.TempDir()), lineartest.New(t, "ENG")
	a.connectLinear(t, there)
	closed, unlabelled, others, changed, same := asked("ENG-1"), asked("ENG-2"), asked("ENG-3"), asked("ENG-4"), asked("ENG-5")
	there.Set(closed, unlabelled, others, changed, same)
	a.looksForLabelled(t)
	events := a.wantEvents(t, "ENG-1", "ENG-2", "ENG-3", "ENG-4", "ENG-5")
	for _, e := range events {
		must(t, a.kept(t).Put(withTask(e)))
	}
	a = a.restart(t) // it reads what the test has written
	a.openStore(t)
	a.connectLinear(t, there)

	later := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	unlabelled.Labels, others.Taken = nil, true
	changed.Text, changed.UpdatedAt = "Repair it soon", later
	same.UpdatedAt = later // somebody has only moved it
	there.Set(unlabelled, others, changed, same)
	a.looksForLabelled(t)
	events = a.wantEvents(t, "ENG-4", "ENG-5")
	if e := events["issue linear eng eng-4"]; e.IsRead() || !strings.Contains(e.Prompt, "Repair it soon") {
		t.Errorf("an issue with another text is %+v", e)
	}
	if e := events["issue linear eng eng-5"]; !e.IsRead() {
		t.Error("an issue with the same text is read again")
	}
}

func withTask(e automation.Event) automation.Event {
	e.Proposal = &automation.Proposal{Title: "Repair it", Text: "It is wrong."}
	return e
}

// Everybody can write in some issues, so it counts who has set the label.
func TestInboxIssues_TakesNoneThatNobodyStandsFor(t *testing.T) {
	t.Parallel()
	a, there := newManagedAPI(t, t.TempDir()), lineartest.New(t, "ENG")
	a.connectLinear(t, there)
	changed := asked("ENG-1")
	there.Set(changed)
	a.looksForLabelled(t)
	a.wantEvents(t, "ENG-1")

	changed.UpdatedAt = time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	changed.Edits = []lineartest.Edit{{At: changed.UpdatedAt}} // by an integration, for somebody outside
	there.Set(changed)
	a.looksForLabelled(t)
	a.wantEvents(t)
	there.Asked()
	a.looksForLabelled(t)
	if again := there.Asked(); slices.Contains(again, "issue") {
		t.Errorf("an issue that nobody has changed is read again: %q", again)
	}

	changed.UpdatedAt = changed.UpdatedAt.Add(time.Hour)
	changed.Labels = append(changed.Labels, lineartest.Label{Name: "agent", By: "mara", At: changed.UpdatedAt})
	there.Set(changed)
	a.looksForLabelled(t)
	a.wantEvents(t, "ENG-1")
}

// A label that many issues have would fill the Inbox, and the backlog.
func TestInboxIssues_TakesTwentyAtATime(t *testing.T) {
	t.Parallel()
	a, there := newManagedAPI(t, t.TempDir()), lineartest.New(t, "ENG")
	a.connectLinear(t, there)
	// What the person has made of an issue takes the place of none.
	_, err := a.s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "By hand", About: &store.About{Kind: store.AboutIssue, Tracker: store.TrackerLinear, Source: "ENG", ID: "ENG-99"}})
	must(t, err)
	var all []lineartest.Issue
	var want []string
	for i := range 23 {
		all = append(all, asked(fmt.Sprintf("ENG-%d", i+1)))
		if i >= 3 {
			want = append(want, all[i].Name)
		}
	}
	there.Set(all...) // the last one has waited longest
	a.looksForLabelled(t)
	a.wantEvents(t, want...)

	// A task takes the place of its event, and the next issue follows when one is not wanted.
	rec := a.do(http.MethodPost, "/inbox-events/task", `{"id":"issue linear eng eng-23"}`)
	wantReply(t, rec, http.StatusCreated, "ENG-23 is wrong")
	a.looksForLabelled(t)
	want = slices.DeleteFunc(want, func(name string) bool { return name == "ENG-23" })
	a.wantEvents(t, want...)
	wantReply(t, a.patch(decode[store.Task](t, rec).ID, `{"status":"cancelled"}`), http.StatusOK, "")
	wantReply(t, a.do(http.MethodPost, "/inbox-events/ignore", `{"id":"issue linear eng eng-22"}`), http.StatusNoContent, "")
	a.looksForLabelled(t)
	want = slices.DeleteFunc(want, func(name string) bool { return name == "ENG-22" })
	a.wantEvents(t, append(want, "ENG-3", "ENG-2")...)
}

func TestInboxIssues_LeavesThoseOfOthers(t *testing.T) {
	t.Parallel()
	a, there := newManagedAPI(t, t.TempDir()), lineartest.New(t, "ENG")
	a.connectLinear(t, there)
	mine, others := asked("ENG-1"), asked("ENG-2")
	mine.Mine, others.Taken = true, true
	there.Set(asked("ENG-3"), others, mine)
	a.looksForLabelled(t)
	a.wantEvents(t, "ENG-3", "ENG-1")
}

// Each computer of a team looks for itself, so an issue of nobody would become two tasks.
func TestInboxIssues_TakesOwnOnTheBoardOfATeam(t *testing.T) {
	o := newOffice(t)
	o.share()
	there := lineartest.New(t, "ENG")
	o.hers.connectLinear(t, there)
	mine := asked("ENG-1")
	mine.Mine = true
	there.Set(mine, asked("ENG-2")) // the last one is looked at first
	wantReply(t, o.hers.do(http.MethodPut, "/inbox-sources/linear", `{"label":"agent"}`), http.StatusOK, `{"sources":[{"id":"linear"`)
	if all := o.hers.do(http.MethodGet, "/inbox-sources", "").Body.String(); strings.Contains(all, `"errors"`) {
		t.Errorf("an error of nobody would be read by each computer: %s", all)
	}
	testwait.For(t, func() bool {
		events, err := o.hers.kept(t).Events()
		must(t, err)
		return len(events) > 0
	})
	o.hers.wantEvents(t, "ENG-1")
}

func TestInboxIssues_AreInOneOfTwoWorkspaces(t *testing.T) {
	t.Parallel()
	a, there := newManagedAPI(t, t.TempDir()), lineartest.New(t, "ENG")
	a.connectLinear(t, there)
	there.Set(asked("ENG-1"), asked("ENG-2"))
	b := a.in(a.createWorkspace(t, "website", t.TempDir()))
	b.openStore(t)
	a.looksForLabelled(t)
	b.looksForLabelled(t)
	a.wantEvents(t, "ENG-1", "ENG-2")
	b.wantEvents(t)

	// What was decided in one of them is decided.
	wantReply(t, a.do(http.MethodPost, "/inbox-events/ignore", `{"id":"issue linear eng eng-1"}`), http.StatusNoContent, "")
	wantReply(t, a.do(http.MethodPost, "/inbox-events/task", `{"id":"issue linear eng eng-2"}`), http.StatusCreated, "")
	b.looksForLabelled(t)
	b.wantEvents(t)
}

// There is no second question about an issue: not after a restart, not when its task was
// deleted, and not under the name that it has in another team.
func TestInboxIssues_AreDecidedOnce(t *testing.T) {
	t.Parallel()
	a, there := newManagedAPI(t, t.TempDir()), lineartest.New(t, "ENG", "OPS")
	a.connectLinear(t, there)
	there.Set(asked("ENG-1"), asked("ENG-2"))
	a.looksForLabelled(t)
	made := a.do(http.MethodPost, "/inbox-events/task", `{"id":"issue linear eng eng-1"}`)
	wantReply(t, made, http.StatusCreated, `"status":"backlog"`)
	again := a.do(http.MethodPost, "/inbox-events/task", `{"id":"issue linear eng eng-1"}`)
	if id := decode[store.Task](t, made).ID; decode[store.Task](t, again).ID != id || len(a.s.ListTasks(t.Context(), true)) != 1 {
		t.Errorf("a second press has made another task: %s", again.Body)
	}
	wantReply(t, a.do(http.MethodPost, "/inbox-events/ignore", `{"id":"issue linear eng eng-2"}`), http.StatusNoContent, "")
	for _, step := range []string{"task", "ignore"} {
		wantReply(t, a.do(http.MethodPost, "/inbox-events/"+step, `{"id":"issue linear eng eng-2"}`), http.StatusNotFound, "inbox_event_not_found")
	}
	must(t, a.s.DeleteTask(t.Context(), decode[store.Task](t, made).ID, ""))
	a.looksForLabelled(t)
	a.wantEvents(t)

	moved := asked("OPS-7")
	moved.Formerly = []string{"ENG-1"}
	there.Set(asked("OPS-8"), moved, asked("ENG-2"))
	next := a.restart(t)
	next.connectLinear(t, there)
	next.openStore(t)
	next.looksForLabelled(t)
	next.wantEvents(t, "OPS-8")
}

// What a tracker does not answer is asked again later, and the person sees why nothing comes.
func TestInboxIssues_RestWhenTheyCannotBeRead(t *testing.T) {
	t.Parallel()
	a, there := newManagedAPI(t, t.TempDir()), lineartest.New(t, "ENG")
	a.connectLinear(t, there)
	there.Set(asked("ENG-1"))
	a.looksForLabelled(t)
	there.Refuse("teams", lineartest.Unavailable)
	a.looksForLabelled(t)
	a.wantEvents(t, "ENG-1") // nobody knows that it is gone
	wantReply(t, a.do(http.MethodGet, "/inbox-sources", ""), http.StatusOK, `"problem":"Linear is not responding. Try again in a few minutes."`)
}
