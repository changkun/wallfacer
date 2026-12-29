// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/linear/lineartest"
	"latere.ai/x/wallfacer/internal/store"
)

// asked is an issue with the label "agent", which a person has set.
func asked(name string) lineartest.Issue {
	return lineartest.Issue{
		Name: name, Title: name + " is wrong", Text: "Repair " + name, Author: "bob",
		Labels: []lineartest.Label{{Name: "Agent", By: "mara", At: time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)}},
	}
}

// takesIssues has the issues with the label become tasks, and looks for them now.
func (a *api) takesIssues(t *testing.T) {
	t.Helper()
	wantReply(t, a.do(http.MethodPut, "/automation", `{"issues":true,"issue_label":"agent"}`), http.StatusOK, `"issues":true,"issue_label":"agent"`)
	a.settle(t)
}

// wantFromIssues compares the issues that have a task, the first of the backlog first.
func (a *api) wantFromIssues(t *testing.T, want ...string) {
	t.Helper()
	var got []string
	for _, task := range a.s.ListTasks(t.Context(), true) {
		if task.About != nil && task.About.Kind == store.AboutIssue {
			got = append(got, task.About.ID)
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("the tasks are for %q, want %q", got, want)
	}
}

func TestAutomation_TakesIssuesWithALabel(t *testing.T) {
	t.Parallel()
	a, there := newManagedAPI(t, t.TempDir()), lineartest.New(t, "ENG", "OPS")
	c := a.connect(t, "", "")
	c.wantRow(t, "issues", false)
	a.connectLinear(t, there)
	c.wantRow(t, "issues", true)
	there.Set(asked("ENG-1"), lineartest.Issue{Name: "ENG-2"})

	for body, code := range map[string]string{
		`{"issues":true}`:                     "issue_label_missing",
		`{"issues":true,"issue_label":" "}`:   "issue_label_missing",
		`{"issues":true,"issue_label":"agn"}`: "issue_label_unknown",
	} {
		wantReply(t, a.do(http.MethodPut, "/automation", body), http.StatusUnprocessableEntity, code)
	}
	wantReply(t, a.do(http.MethodPut, "/automation", `{"errors":false}`), http.StatusOK, `"issues":false,"issue_label":""`)

	a.takesIssues(t)
	a.wantFromIssues(t, "ENG-1")
	task := a.s.ListTasks(t.Context(), true)[0]
	if about := task.About; task.Status != store.TaskStatusBacklog || task.Title != "ENG-1 is wrong" || !strings.Contains(task.Prompt, "Repair ENG-1") || !about.Closes || about.Source != "ENG" {
		t.Errorf("the task is %s, %q for %+v with the prompt\n%s", task.Status, task.Title, about, task.Prompt)
	}
	if !a.hasEvent(t, task.ID, store.EventTypeStateChange, `"trigger":"issue"`) {
		t.Error("the history does not say what it was made from")
	}

	// There is no other task for it, also when the person does not want that one.
	must(t, a.s.DeleteTask(t.Context(), task.ID, ""))
	a.takesIssues(t)
	a.wantFromIssues(t)

	// The next server goes on, and knows the issue also by another name.
	moved := asked("OPS-7")
	moved.Formerly = []string{"ENG-1"}
	there.Set(asked("OPS-8"), moved) // the last one is looked at first
	next := a.restart(t)
	next.connectLinear(t, there)
	next.openStore(t)
	next.automate(t)
	waittest.For(t, waitLimit, func() bool { return len(next.s.ListTasks(t.Context(), true)) > 0 })
	next.wantFromIssues(t, "OPS-8")
	wantReply(t, next.do(http.MethodPut, "/automation", `{"issue_label":""}`), http.StatusOK, `"issues":false,"issue_label":""`)
}

// Everybody can write in some issues, so it counts who has set the label.
func TestAutomation_TakesNoIssueThatNobodyStandsFor(t *testing.T) {
	t.Parallel()
	a, there := newManagedAPI(t, t.TempDir()), lineartest.New(t, "ENG")
	a.connectLinear(t, there)
	changed := asked("ENG-1")
	changed.UpdatedAt = time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	changed.Edits = []lineartest.Edit{{At: changed.UpdatedAt}} // by an integration, for somebody outside
	there.Set(changed)
	a.takesIssues(t)
	a.wantFromIssues(t)
	there.Asked()
	a.takesIssues(t)
	if again := there.Asked(); slices.Contains(again, "issue") {
		t.Errorf("an issue that nobody has changed is read again: %q", again)
	}

	changed.UpdatedAt = changed.UpdatedAt.Add(time.Hour)
	changed.Labels = append(changed.Labels, lineartest.Label{Name: "agent", By: "mara", At: changed.UpdatedAt})
	there.Set(changed)
	a.takesIssues(t)
	a.wantFromIssues(t, "ENG-1")
}

// A label that many issues have would start as many agents at the first press.
func TestAutomation_TakesTwentyIssuesAtATime(t *testing.T) {
	t.Parallel()
	a, there := newManagedAPI(t, t.TempDir()), lineartest.New(t, "ENG")
	a.connectLinear(t, there)
	// What the person has made of an issue takes the place of none.
	if _, err := a.s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "By hand", About: &store.About{Kind: store.AboutIssue, Source: "ENG", ID: "ENG-99"}}); err != nil {
		t.Fatal(err)
	}
	var all []lineartest.Issue
	for i := range 23 {
		all = append(all, asked(fmt.Sprintf("ENG-%d", i+1)))
	}
	there.Set(all...) // the last one has waited longest
	a.takesIssues(t)
	want := []string{"ENG-99"}
	for i := range 20 {
		want = append([]string{fmt.Sprintf("ENG-%d", 23-i)}, want...)
	}
	a.wantFromIssues(t, want...)
	a.takesIssues(t)
	a.wantFromIssues(t, want...)

	// The next one follows a task that is done or not wanted.
	oldest := a.s.ListTasks(t.Context(), true)[19]
	wantReply(t, a.patch(oldest.ID, `{"status":"cancelled"}`), http.StatusOK, "")
	a.takesIssues(t)
	a.wantFromIssues(t, append([]string{"ENG-3"}, want...)...)
}

func TestAutomation_LeavesTheIssuesOfOthers(t *testing.T) {
	t.Parallel()
	a, there := newManagedAPI(t, t.TempDir()), lineartest.New(t, "ENG")
	a.connectLinear(t, there)
	mine, others := asked("ENG-1"), asked("ENG-2")
	mine.Mine, others.Taken = true, true
	there.Set(asked("ENG-3"), others, mine)
	a.takesIssues(t)
	a.wantFromIssues(t, "ENG-3", "ENG-1") // the one that changed last is above
}

// Each computer of a team looks for itself, so an issue of nobody would become two tasks.
func TestAutomation_TakesOwnIssuesOnTheBoardOfATeam(t *testing.T) {
	o := newOffice(t)
	o.share()
	there := lineartest.New(t, "ENG")
	o.hers.connectLinear(t, there)
	mine := asked("ENG-1")
	mine.Mine = true
	there.Set(mine, asked("ENG-2")) // the last one is looked at first
	wantReply(t, o.hers.do(http.MethodPut, "/automation", `{"issues":true,"issue_label":"agent"}`), http.StatusOK, "")
	waittest.For(t, waitLimit, func() bool { return len(o.hers.s.ListTasks(t.Context(), true)) > 0 })
	o.hers.wantFromIssues(t, "ENG-1")
}

func TestAutomation_MakesOneTaskOfAnIssueForTwoWorkspaces(t *testing.T) {
	t.Parallel()
	a, there := newManagedAPI(t, t.TempDir()), lineartest.New(t, "ENG")
	a.connectLinear(t, there)
	there.Set(asked("ENG-1"))
	b := a.in(a.createWorkspace(t, "website", t.TempDir()))
	b.openStore(t)
	a.takesIssues(t)
	b.takesIssues(t)
	a.wantFromIssues(t, "ENG-1")
	b.wantFromIssues(t)
}

// What a tracker does not answer is asked again later, and the person sees why nothing comes.
func TestAutomation_RestsWhenIssuesCannotBeRead(t *testing.T) {
	t.Parallel()
	a, there := newManagedAPI(t, t.TempDir()), lineartest.New(t, "ENG")
	a.connectLinear(t, there)
	there.Set(asked("ENG-1"))
	there.Refuse("teams", lineartest.Unavailable)
	a.takesIssues(t)
	a.wantFromIssues(t)
	if state := a.do(http.MethodGet, "", "").Body.String(); !strings.Contains(state, `{"name":"issues","healthy":false`) {
		t.Errorf("the state does not say that it rests: %s", state)
	}
}
