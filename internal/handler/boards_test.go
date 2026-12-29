// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// A server has several workspaces open at once. These tests use two or more of
// them, as people do who have the console open in two tabs.

// in returns the api for the requests about another workspace of the same server.
func (a *api) in(ws workspaceReply) *api {
	other := *a
	other.ws = ws.ID
	return &other
}

func (a *api) createTask(t *testing.T, prompt string) uuid.UUID {
	t.Helper()
	rec := a.do(http.MethodPost, "/tasks", toJSON(t, map[string]string{"prompt": prompt}))
	wantReply(t, rec, http.StatusCreated, "")
	return decode[store.Task](t, rec).ID
}

// openWorkspaces returns the ids of the workspaces that the server has open.
func (a *api) openWorkspaces() []string {
	var ids []string
	for _, open := range a.m.Opened() {
		ids = append(ids, open.WorkspaceID)
	}
	return ids
}

func TestBoards_TwoTabsShowTwoWorkspaces(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t)
	parser := a.in(a.createWorkspace(t, "parser", t.TempDir()))
	website := a.in(a.createWorkspace(t, "website", t.TempDir()))
	inParser, inWebsite := parser.connect(t, "", ""), website.connect(t, "", "")
	inParser.next(t, "snapshot")
	inWebsite.next(t, "snapshot")

	// Whoever opens the website moves nobody away from the parser.
	wantReply(t, a.do(http.MethodPost, "/api/workspaces/"+website.ws+"/open", ""), http.StatusOK, "")
	task := parser.createTask(t, "a task of the parser")
	if got := inParser.next(t, "task-updated").tasks(t); got[0].ID != task {
		t.Errorf("the tab of the parser hears of %v, want the new task", got)
	}
	other := website.createTask(t, "a task of the website")
	if got := inWebsite.next(t, "task-updated").tasks(t); got[0].ID != other {
		t.Errorf("the first that the tab of the website hears is %v, want its own new task", got)
	}

	for _, tab := range []struct {
		*api
		has, hasNot uuid.UUID
	}{{parser, task, other}, {website, other, task}} {
		if list := decode[[]taskEntry](t, tab.do(http.MethodGet, "/tasks", "")); len(list) != 1 || list[0].ID != tab.has {
			t.Errorf("the workspace has %v, want its one task", list)
		}
		wantReply(t, tab.get(tab.hasNot, ""), http.StatusNotFound, `"task_not_found"`)
		wantReply(t, tab.patch(tab.hasNot, `{"tags":["x"]}`), http.StatusNotFound, `"task_not_found"`)
	}
}

// The console starts with the workspace that was opened last, which is the first
// of the list.
func TestBoards_OpenedLastComesFirst(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t)
	first, second := a.createWorkspace(t, "first", t.TempDir()), a.createWorkspace(t, "second", t.TempDir())
	for _, ws := range []workspaceReply{first, second, first} {
		wantReply(t, a.do(http.MethodPost, "/api/workspaces/"+ws.ID+"/open", ""), http.StatusOK, `"id":"`+ws.ID+`"`)
		a = a.restart(t)
		list := a.do(http.MethodGet, "/api/workspaces", "").Body.String()
		if !strings.HasPrefix(list, `{"workspaces":[{"id":"`+ws.ID+`"`) {
			t.Errorf("after %s was opened the list is %s", ws.ID, list)
		}
	}
}

// A request that came while the server stops does not open its workspace again, whose files
// may be another server's by then.
func TestBoards_NoneOpensOnceTheServerHasStopped(t *testing.T) {
	t.Parallel()
	first := newManagedAPI(t)
	first.ws = first.createWorkspace(t, "parser", t.TempDir()).ID
	for range 20 { // the requests have to meet the end of the server at a certain moment
		a := first.restart(t)
		var tabs sync.WaitGroup
		opened := make(chan struct{}, 8)
		for range cap(opened) {
			tabs.Go(func() {
				for ok := a.do(http.MethodGet, "", "").Code; ok == http.StatusOK; ok = a.do(http.MethodGet, "", "").Code {
					select {
					case opened <- struct{}{}:
					default:
					}
				}
			})
		}
		<-opened
		a.h.Close()
		tabs.Wait()
		if open := a.openWorkspaces(); len(open) > 0 {
			t.Fatalf("%v is open after the server has stopped", open)
		}
	}
}

// Every workspace follows its own switches after the server has started, though
// nobody looks at it. One in which they are off starts nothing.
func TestBoards_AutomationRunsWhereNobodyLooks(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t)
	a.r.circuitOpen.Store(true) // the first server cannot start agents
	alone := a.in(a.createWorkspace(t, "left alone", t.TempDir()))
	wantReply(t, alone.do(http.MethodPut, "/automation", `{"autoimplement":true}`), http.StatusOK, `"autoimplement":true`)
	wanted := alone.createTask(t, "add a parser")
	byHand := a.in(a.createWorkspace(t, "by hand", t.TempDir()))
	unwanted := byHand.createTask(t, "think about it")
	wantReply(t, byHand.do(http.MethodPost, "/routines", `{"prompt":"check links","interval_minutes":30}`), http.StatusCreated, "")

	a = a.restart(t)
	a.automate(t)
	waittest.For(t, waitLimit, func() bool { _, started := a.r.run(wanted); return started })
	byHand = a.in(workspaceReply{ID: byHand.ws})
	waittest.For(t, waitLimit, func() bool { return byHand.routines(t)[0].NextRun != nil })
	if _, started := a.r.run(unwanted); started {
		t.Error("a task was started in a workspace whose switches are off")
	}
	wantReply(t, byHand.do(http.MethodGet, "", ""), http.StatusOK, `"autoimplement":false`)
	wantReply(t, a.in(workspaceReply{ID: alone.ws}).do(http.MethodGet, "", ""), http.StatusOK, `"autoimplement":true`)
}

// A routine runs at its time in a workspace that nobody has opened since the
// server started.
func TestBoards_RoutineRunsWhereNobodyLooks(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	last := time.Now().Add(-26 * time.Hour)
	routine, err := a.s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{
		Prompt: "check links", Kind: store.TaskKindRoutine, RoutineIntervalSeconds: 3600, RoutineEnabled: true,
	})
	must(t, err)
	must(t, a.s.UpdateRoutineLastFiredAt(t.Context(), routine.ID, &last))
	a = a.restart(t)
	a.automate(t)
	waittest.For(t, waitLimit, func() bool { return a.r.started() == 1 })
}

// The limit of the server holds for all workspaces together. When a task ends in
// one of them, the next starts in the other.
func TestBoards_OneLimitForTheServer(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		a := newManagedAPI(t)
		a.r.AgentLimit = 1
		a.automate(t)
		var tabs []*api
		var tasks []uuid.UUID
		for _, name := range []string{"first", "second"} {
			tab := a.in(a.createWorkspace(t, name, t.TempDir()))
			wantReply(t, tab.do(http.MethodPut, "/automation", `{"autoimplement":true}`), http.StatusOK, "")
			tabs, tasks = append(tabs, tab), append(tasks, tab.createTask(t, "a task of the "+name))
			synctest.Wait()
		}
		if _, started := a.r.run(tasks[0]); !started || a.r.started() != 1 {
			t.Fatalf("%d tasks run, want the one of the first workspace", a.r.started())
		}

		wantReply(t, tabs[0].patch(tasks[0], `{"status":"cancelled"}`), http.StatusOK, "")
		synctest.Wait()
		if _, started := a.r.run(tasks[1]); !started {
			t.Error("the other workspace was not told that there is room")
		}
	})
}

// The list of workspaces shows how many tasks each has at work, also those that
// the tab does not show. Those of other people are not among them.
func TestBoards_CountsOfTheOtherWorkspaces(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t)
	a.user = &auth.Identity{Sub: "bob"}
	hidden := a.in(a.createWorkspace(t, "of somebody else", t.TempDir()))
	a.user = &auth.Identity{Sub: "alice"}
	shown, other := a.in(a.createWorkspace(t, "shown", t.TempDir())), a.in(a.createWorkspace(t, "other", t.TempDir()))
	stream := shown.connect(t, "", "")
	stream.next(t, "snapshot")

	for _, tab := range []*api{hidden, other} {
		wantReply(t, tab.patch(tab.createTask(t, "add a parser"), `{"status":"in_progress"}`), http.StatusOK, "")
	}
	want := `{"workspace":"` + other.ws + `","in_progress":1,"waiting":0}`
	for {
		select {
		case counts := <-stream.counts:
			if strings.Contains(counts, hidden.ws) {
				t.Fatalf("the stream of alice tells of the workspace of bob: %s", counts)
			}
			if strings.Contains(counts, want) {
				return
			}
		case <-time.After(waitLimit):
			t.Fatalf("no event says %s", want)
		}
	}
}

// A workspace closes when nobody has asked for it for a while, unless it has
// something to do. It opens again with the next request.
func TestBoards_IdleOnesClose(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		a := newManagedAPI(t)
		create := func(name string) *api { return a.in(a.createWorkspace(t, name, t.TempDir())) }
		idle, looked, switched, scheduled, working := create("idle"), create("looked at"), create("with a switch"), create("with a routine"), create("with a task")
		closing := create("with an issue to close")
		a.automate(t)
		id := idle.createTask(t, "later")
		tab := looked.connect(t, "", "")
		wantReply(t, switched.do(http.MethodPut, "/automation", `{"autosubmit":true}`), http.StatusOK, "")
		wantReply(t, scheduled.do(http.MethodPost, "/routines", `{"prompt":"check links","interval_minutes":6000}`), http.StatusCreated, "")
		wantReply(t, working.patch(working.createTask(t, "now"), `{"status":"in_progress"}`), http.StatusOK, "")

		opened, leave, err := a.m.Open(closing.ws)
		must(t, err)
		closing.s = opened.Store
		closing.landed(t, inLinear("ENG-7"), closing.folders(t)[0], "main", "c1")
		leave()

		time.Sleep(3 * constants.BoardIdleTimeout)
		open := a.openWorkspaces()
		for _, busy := range []*api{looked, switched, scheduled, working, closing} {
			if !slices.Contains(open, busy.ws) {
				t.Errorf("the workspace %s has closed though it is in use", busy.ws)
			}
		}
		if slices.Contains(open, idle.ws) {
			t.Error("the workspace that nobody uses is still open")
		}
		tab.hangUp()
		time.Sleep(3 * constants.BoardIdleTimeout)
		if slices.Contains(a.openWorkspaces(), looked.ws) {
			t.Error("a workspace is still open after its last tab was closed")
		}
		time.Sleep(24 * time.Hour)
		if slices.Contains(a.openWorkspaces(), closing.ws) {
			t.Error("a workspace is still open a day after its work has landed")
		}
		wantReply(t, idle.get(id, ""), http.StatusOK, `"prompt":"later"`)
	})
}

// A tab that shows a workspace while it is deleted elsewhere is told so: its
// stream ends, and what it asks next is answered like for one that never existed.
func TestBoards_DeletedInAnotherTab(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t)
	tab := a.in(a.createWorkspace(t, "parser", t.TempDir()))
	tab.createTask(t, "a task")
	stream := tab.connect(t, "", "")
	stream.next(t, "snapshot")

	wantReply(t, a.do(http.MethodDelete, "/api/workspaces/"+tab.ws, ""), http.StatusOK, "")
	testwait.Closed(t, stream.events)
	for _, path := range []string{"", "/tasks", "/git/status"} {
		wantReply(t, tab.do(http.MethodGet, path, ""), http.StatusNotFound, `"workspace_not_found"`)
	}
	if open := a.openWorkspaces(); len(open) != 0 {
		t.Errorf("the server has %v open", open)
	}
}

// A task that used up its context stops the automation of its own workspace, and a restart does not start it again.
func TestBoards_StopImplementingInTheWorkspaceOfTheTask(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t)
	first, second := a.in(a.createWorkspace(t, "first", t.TempDir())), a.in(a.createWorkspace(t, "second", t.TempDir()))
	task := first.createTask(t, "too long")
	for _, tab := range []*api{first, second} {
		wantReply(t, tab.do(http.MethodPut, "/automation", `{"autoimplement":true}`), http.StatusOK, "")
	}
	a.h.StopImplementing(t.Context(), task)
	stopped := func(a *api) {
		t.Helper()
		wantReply(t, a.in(workspaceReply{ID: first.ws}).do(http.MethodGet, "", ""), http.StatusOK, `"autoimplement":false`)
		wantReply(t, a.in(workspaceReply{ID: second.ws}).do(http.MethodGet, "", ""), http.StatusOK, `"autoimplement":true`)
	}
	stopped(a)
	stopped(a.restart(t))
}

// A handler that is closed opens nothing any more.
func TestBoards_ClosedServer(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	a.h.Close()
	wantReply(t, a.do(http.MethodGet, "/tasks", ""), http.StatusInternalServerError, `"workspace_not_opened"`)
}
