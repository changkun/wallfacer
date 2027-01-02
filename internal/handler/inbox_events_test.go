// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/automation"
	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/github/githubtest"
	"latere.ai/x/wallfacer/internal/linear/lineartest"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

const aTask = `{"title":"Free the memory","text":"It is never freed.","done":["A test runs for an hour"],"project":"Memory"}`

// hasEvents runs a test on a workspace that has just got an error, "no memory left", with a choice
// for it. first is done before the agent reads.
func hasEvents(t *testing.T, choice string, first func(a *api), test func(t *testing.T, a *api, folder string, told func() []notice.Notice)) {
	t.Helper()
	t.Parallel()
	tellsOfProduction(t, false, func(t *testing.T, a *api, folder string, told func() []notice.Notice) {
		wantReply(t, a.do(http.MethodPut, "/api/env", `{"notify_waiting":true}`), http.StatusNoContent, "")
		a.project(t, "Memory", "")
		a.answers(aTask, nil)
		if first != nil {
			first(a)
		}
		a.chooses(t, "errors", choice)
		time.Sleep(2 * time.Second) // what says writes began a second ago
		alsoSays(t, folder, "no memory left")
		time.Sleep(untilAsked)
		test(t, a, folder, told)
	})
}

// waitingEvent returns the only thing in the Inbox.
func (a *api) waitingEvent(t *testing.T) core.InboxItem {
	t.Helper()
	items := a.inbox(t).Items
	if len(items) != 1 || items[0].Event == nil {
		t.Fatalf("in the Inbox is %+v, want one event", items)
	}
	return items[0]
}

func (a *api) decides(t *testing.T, step string, e *core.InboxEvent) store.Task {
	t.Helper()
	rec := a.do(http.MethodPost, "/inbox-events/"+step, toJSON(t, map[string]string{"id": e.ID}))
	if step == "ignore" {
		wantReply(t, rec, http.StatusNoContent, "")
		return store.Task{}
	}
	wantReply(t, rec, http.StatusCreated, "")
	return decode[store.Task](t, rec)
}

func TestInboxEvents_AskFirst(t *testing.T) {
	hasEvents(t, `{"takes":"ask"}`, nil, func(t *testing.T, a *api, _ string, told func() []notice.Notice) {
		item := a.waitingEvent(t)
		if p := item.Event.Proposal; p == nil || p.Title != "Free the memory" || p.Text != "It is never freed." || !slices.Equal(p.Done, []string{"A test runs for an hour"}) || item.Event.Source != automation.Errors {
			t.Errorf("the event is %+v with %+v", item.Event, p)
		}
		if n := len(a.s.ListTasks(t.Context(), true)); n != 0 {
			t.Errorf("there are %d tasks", n)
		}
		made := a.decides(t, "task", item.Event)
		task := a.task(t, made.ID)
		if task.Title != "Free the memory" || task.Criteria != "- A test runs for an hour" || task.Status != store.TaskStatusBacklog || task.About.ID != "no memory left" || task.Project == "" {
			t.Errorf("the task is %+v", task)
		}
		if !strings.Contains(task.Prompt, "> It is never freed.") || !strings.Contains(task.Prompt, "no memory left") {
			t.Errorf("the prompt is\n%s", task.Prompt)
		}
		if !a.hasEvent(t, task.ID, store.EventTypeStateChange, `"trigger":"user"`) {
			t.Error("the history does not say that a person has created it")
		}
		a.wantItems(t, "after the decision")
		time.Sleep(untilAsked)
		a.wantItems(t, "an hour later")
		wantTold(t, told())
	})
}

func TestInboxEvents_Create(t *testing.T) {
	hasEvents(t, `{"takes":"create"}`, nil, func(t *testing.T, a *api, folder string, told func() []notice.Notice) {
		a.wantItems(t, "after the task was created")
		tasks := a.s.ListTasks(t.Context(), true)
		if len(tasks) != 1 || tasks[0].Title != "Free the memory" || tasks[0].Status != store.TaskStatusBacklog {
			t.Fatalf("the tasks are %+v", tasks)
		}
		if !a.hasEvent(t, tasks[0].ID, store.EventTypeStateChange, `"trigger":"error"`) {
			t.Error("the history does not say what it was made from")
		}
		wantTold(t, told(), notice.Notice{Title: "Free the memory", Text: "Task created from an error in production · tally", Path: "/board?task=" + tasks[0].ID.String(), Workspace: a.ws})

		// The person does not want it. There is no other one, also after a restart.
		must(t, a.s.CancelTask(t.Context(), tasks[0].ID))
		must(t, a.s.DeleteTask(t.Context(), tasks[0].ID, ""))
		next := a.restart(t)
		next.openStore(t)
		next.answers(aTask, nil)
		next.automate(t)
		time.Sleep(untilAsked)
		if n := len(next.s.ListTasks(t.Context(), true)); n != 0 {
			t.Errorf("there are %d tasks for what was decided", n)
		}

		next.chooses(t, "errors", `{"takes":"off"}`)
		alsoSays(t, folder, "no disk left")
		time.Sleep(untilAsked)
		if n := len(next.s.ListTasks(t.Context(), true)); n != 0 {
			t.Errorf("there are %d tasks although the source is off", n)
		}
	})
}

// The server stopped after it had made the task and before it had noted that.
func TestInboxEvents_FindsTheTask(t *testing.T) {
	hasEvents(t, `{"takes":"ask"}`, nil, func(t *testing.T, a *api, _ string, _ func() []notice.Notice) {
		event := a.wantEvents(t, "no memory left")
		a.decides(t, "task", a.waitingEvent(t).Event)
		a.app.Close()
		a.remembers(t, event)
		next := a.restart(t)
		next.openStore(t)
		next.answers(aTask, nil)
		next.automate(t)
		time.Sleep(untilAsked)
		next.wantEvents(t)
		if n := len(next.s.ListTasks(t.Context(), true)); n != 1 {
			t.Errorf("there are %d tasks for one error", n)
		}
	})
}

// remembers writes the memory of the workspace as it was when these events waited.
func (a *api) remembers(t *testing.T, events map[string]automation.Event) {
	t.Helper()
	books, err := filepath.Glob(filepath.Join(a.m.DataDir, "*", "automation.json"))
	must(t, err)
	if len(books) != 1 {
		t.Fatalf("the books are %q", books)
	}
	must(t, os.WriteFile(books[0], []byte(toJSON(t, map[string]any{"events": events})), 0o600))
}

// A task that is there already is for the person to see, also when tasks are created without them.
func TestInboxEvents_TheSameAsATask(t *testing.T) {
	var there string
	hasEvents(t, `{"takes":"create"}`, func(a *api) {
		there = a.createTask(t, "Free all memory").String()
		a.answers(`{"title":"Free the memory","text":"It is never freed.","like":1,"same":true}`, nil)
	}, func(t *testing.T, a *api, _ string, _ func() []notice.Notice) {
		p := a.waitingEvent(t).Event.Proposal
		if p.Like == nil || p.Like.ID.String() != there || !p.Same {
			t.Errorf("the event is the same as %+v, want the task %s", p.Like, there)
		}
		if n := len(a.s.ListTasks(t.Context(), true)); n != 1 {
			t.Errorf("there are %d tasks, want one", n)
		}
	})
}

// An agent that does not keep to the form is asked three times. Then the event waits with what
// is known of it, also when tasks are created without the person.
func TestInboxEvents_NoTaskFromTheAgent(t *testing.T) {
	var asked func() []string
	hasEvents(t, `{"takes":"create"}`, func(a *api) { asked = a.answers("I would rather not.", nil) }, func(t *testing.T, a *api, _ string, _ func() []notice.Notice) {
		time.Sleep(untilAsked)
		if n := len(asked()); n != 6 { // each time it is told once what was wrong
			t.Errorf("the agent was asked %d times", n)
		}
		event := a.waitingEvent(t).Event
		if event.Proposal != nil {
			t.Errorf("the event has the task %+v", event.Proposal)
		}
		if made := a.decides(t, "task", event); made.Title != "no memory left" || !strings.Contains(made.Prompt, "no memory left") || strings.Contains(made.Prompt, "Another agent") {
			t.Errorf("the task is %q with the prompt\n%s", made.Title, made.Prompt)
		}
	})
}

// An account at its limit says nothing about the event, however long that lasts.
func TestInboxEvents_WaitsForTheAccount(t *testing.T) {
	hasEvents(t, `{"takes":"ask"}`, func(a *api) { a.answers("", runner.ErrLimit) }, func(t *testing.T, a *api, _ string, _ func() []notice.Notice) {
		wantReply(t, a.do(http.MethodGet, "/inbox-sources", ""), http.StatusOK, `"problem":"The usage limit of the account is reached."`)
		time.Sleep(5 * time.Hour)
		if items := a.inbox(t).Items; len(items) != 1 || items[0].Event != nil {
			t.Errorf("in the Inbox is %+v, want the error as it is", items)
		}
		a.answers(aTask, nil)
		time.Sleep(untilAsked)
		if p := a.waitingEvent(t).Event.Proposal; p == nil {
			t.Error("nobody has read it when the account had room again")
		}
		wantReply(t, a.do(http.MethodGet, "/inbox-sources", ""), http.StatusOK, `"problem":""`)
	})
}

// A person who has the source switched off, or a server that stops, ends the reading.
func TestInboxEvents_EndsWithTheServer(t *testing.T) {
	hasEvents(t, `{"takes":"ask"}`, func(a *api) {
		a.r.AnswerFn = func(ctx context.Context, _ runner.AnswerTurn) (string, error) {
			<-ctx.Done()
			return "", ctx.Err()
		}
	}, func(t *testing.T, a *api, _ string, _ func() []notice.Notice) {
		next := a.restart(t)
		next.openStore(t)
		next.answers(aTask, nil)
		next.automate(t)
		time.Sleep(untilAsked)
		if e := next.waitingEvent(t).Event; e.Proposal == nil {
			t.Error("the next server has not read it")
		}
	})
}

// A rule of the organization that nothing starts without a person holds what would create tasks.
func TestInboxEvents_UnderARule(t *testing.T) {
	t.Parallel()
	repo := atHost(t)
	a, there := newManagedAPI(t, repo).follows(t, repo), lineartest.New(t, "ENG")
	a.says(t, rules.Rules{Alone: rules.AloneNothing})
	a.connectLinear(t, there)
	there.Set(asked("ENG-1"))
	a.answers(`{"title":"Repair ENG-1","text":"It is wrong."}`, nil)
	a.automate(t)
	a.chooses(t, "linear", `{"label":"agent","takes":"create"}`)
	testwait.For(t, func() bool { return len(a.inbox(t).Items) == 1 })
	wantReply(t, a.do(http.MethodGet, "/inbox-sources", ""), http.StatusOK, `"held_by":"Acme"`)
	item := a.waitingEvent(t)
	if item.Kind != core.InboxIssue || item.Title != "ENG-1 is wrong" || item.Why != "Linear issue ENG-1" || item.Event.Proposal.Title != "Repair ENG-1" {
		t.Errorf("in the Inbox is %+v", item)
	}
	if n := len(a.s.ListTasks(t.Context(), true)); n != 0 {
		t.Errorf("there are %d tasks against the rule", n)
	}
	if task := a.decides(t, "task", item.Event); !task.About.Closes || task.About.ID != "ENG-1" {
		t.Errorf("the task is for %+v", task.About)
	}
}

// An issue that nobody has read after some minutes is for the person as it is.
func TestInboxEvents_AnIssueThatNobodyReads(t *testing.T) {
	t.Parallel()
	a, there := newManagedAPI(t, t.TempDir()), lineartest.New(t, "ENG")
	a.connectLinear(t, there)
	there.Set(asked("ENG-1"))
	a.answers("", errors.New("exit 1"))
	a.looksForLabelled(t)
	a.wantItems(t, "while an agent may still read it")
	for _, e := range a.wantEvents(t, "ENG-1") {
		e.At = e.At.Add(-time.Hour)
		must(t, a.kept(t).Put(e))
	}
	next := a.restart(t)
	next.connectLinear(t, there)
	if e := next.waitingEvent(t).Event; e.Proposal != nil {
		t.Errorf("the event is %+v", e)
	}
}

// The repository that an issue is from is the first one that the agent hears of.
func TestInboxEvents_BeginsWithTheRepositoryOfTheIssue(t *testing.T) {
	t.Parallel()
	above := t.TempDir()
	folders := []string{filepath.Join(above, "site"), filepath.Join(above, "tally")}
	for _, folder := range folders {
		must(t, os.MkdirAll(folder, 0o755))
		testrepo.Init(t, folder)
		git(t, folder, "commit", "-q", "--allow-empty", "-m", "begin")
	}
	gh := githubtest.New(t)
	testrepo.Configure(t, folders[1], "remote.origin.url", gh.URL+"/acme/tally.git")
	before := newManagedAPI(t, folders...)
	must(t, before.m.SetInbox(before.ws, automation.Inbox{GitHub: automation.Source{Takes: automation.Ask, Label: "agent"}}))
	a := before.restart(t)
	a.app.SetGitHub(github.NewConnection(func() github.App { return gh.App }, &githubtest.Kept{}))
	a.project(t, "Memory", "")
	heard := a.answers(aTask, nil)
	must(t, a.kept(t).Put(automation.Event{
		About: store.About{Kind: store.AboutIssue, Tracker: store.TrackerGitHub, Source: "acme/tally", ID: "7", Title: "It is slow"}, Prompt: "It is slow", At: time.Now(),
	}))
	a.automate(t)
	testwait.Until(t, func() bool { return len(heard()) > 0 }, "the agent is asked")
	prompt := heard()[0]
	if main, other := strings.Index(prompt, "The files of tally"), strings.Index(prompt, "The files of site"); main < 0 || other < main {
		t.Errorf("the repository of the issue is at %d, and the other one at %d:\n%s", main, other, prompt)
	}
}
