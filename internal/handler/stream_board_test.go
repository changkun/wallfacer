// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"bufio"
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/atwork"
	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/linear/lineartest"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// boardEvent is one event of the task stream.
type boardEvent struct{ id, name, data string }

// tasks reads the task or tasks of the event.
func (e boardEvent) tasks(t *testing.T) []taskEntry {
	t.Helper()
	data := e.data
	if !strings.HasPrefix(data, "[") {
		data = "[" + data + "]"
	}
	var tasks []taskEntry
	if err := json.Unmarshal([]byte(data), &tasks, jsonopt.Read); err != nil {
		t.Fatalf("event %s with %q: %v", e.name, e.data, err)
	}
	return tasks
}

// boardClient is connected to the task stream.
type boardClient struct {
	events chan boardEvent
	parts  chan boardEvent // what the events said of the parts of tasks
	counts chan string     // what the events said that count the tasks of all workspaces
	// previews is what the events said of the previews.
	previews chan string
	agents   chan string
	wrong    chan string // and of production
	team     chan string // and of the board of the team
	rules    chan string // and of the rules of the organization
	projects chan string // and of the projects
	// workspace is what the events said of the workspace itself.
	workspace chan string
	hangUp    func()
}

type streamedResponse struct {
	header http.Header
	io.Writer
}

func (w streamedResponse) Header() http.Header { return w.header }
func (w streamedResponse) WriteHeader(int)     {}
func (w streamedResponse) Flush()              {}

// connect opens the task stream. The client is gone once hangUp returns.
func (a *api) connect(t *testing.T, query, lastEventID string) *boardClient {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, a.address("/tasks/stream"+query), nil).WithContext(ctx)
	if a.user != nil {
		req = req.WithContext(auth.WithIdentity(req.Context(), a.user))
	}
	if lastEventID != "" {
		req.Header.Set("Last-Event-ID", lastEventID)
	}
	received, sent := io.Pipe()
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		a.mux.ServeHTTP(streamedResponse{http.Header{}, sent}, req)
		_ = sent.Close()
	}()
	c := &boardClient{events: make(chan boardEvent, 1024), parts: make(chan boardEvent, 1024), counts: make(chan string, 1024), previews: make(chan string, 1024), agents: make(chan string, 1024), wrong: make(chan string, 1024), team: make(chan string, 1024), rules: make(chan string, 1024), projects: make(chan string, 1024), workspace: make(chan string, 1024)}
	go func() {
		defer close(c.events)
		var event boardEvent
		lines := bufio.NewScanner(received)
		lines.Buffer(nil, 1<<20)
		for lines.Scan() {
			field, value, _ := strings.Cut(lines.Text(), ": ")
			switch field {
			case "id":
				event.id = value
			case "event":
				event.name = value
			case "data":
				event.data = value
			case "":
				switch event.name {
				case "parts", "part-updated":
					c.parts <- event
				case "counts":
					c.counts <- event.data
				case "previews":
					c.previews <- event.data
				case "agents":
					c.agents <- event.data
				case "production":
					c.wrong <- event.data
				case "team":
					c.team <- event.data
				case "rules":
					c.rules <- event.data
				case "projects":
					c.projects <- event.data
				case "workspace":
					c.workspace <- event.data
				case "heartbeat":
				default:
					c.events <- event
				}
				event = boardEvent{}
			}
		}
	}()
	c.hangUp = func() {
		cancel()
		_ = received.Close()
		testwait.Closed(t, ended)
	}
	t.Cleanup(c.hangUp)
	return c
}

// next returns the next event, which has to have the given name.
func (c *boardClient) next(t *testing.T, name string) boardEvent {
	t.Helper()
	select {
	case event, ok := <-c.events:
		if !ok || event.name != name {
			t.Fatalf("the stream sent %+v, want %s", event, name)
		}
		return event
	case <-time.After(waitLimit):
		t.Fatalf("no event, want %s", name)
	}
	return boardEvent{}
}

// tells returns what the next event says of the workspace.
func (c *boardClient) tells(t *testing.T) string {
	t.Helper()
	select {
	case state := <-c.workspace:
		return state
	case <-time.After(longestPause):
		t.Fatal("the stream says nothing more of the workspace")
		return ""
	}
}

func (a *api) rename(t *testing.T, id uuid.UUID, title string) {
	t.Helper()
	must(t, a.s.UpdateTaskTitle(context.Background(), id, title))
}

// The snapshot holds the live tasks. Whatever happens to a task afterwards is
// one event with the whole task, or with its id when it was deleted.
func TestTaskStream_WhatHappensToATask(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.seedArchived(t, "old")
	id := a.seed(t, store.TaskStatusDone, "")
	ids := toJSON(t, map[string]any{"ids": []uuid.UUID{id}})
	c := a.connect(t, "", "")
	if got := c.next(t, "snapshot").tasks(t); len(got) != 1 || got[0].ID != id {
		t.Fatalf("the snapshot holds %+v, want the live task", got)
	}

	steps := []struct {
		name, method, path, body string
		event                    string
		archived                 bool
	}{
		{"archived alone", http.MethodPatch, taskPath(id), `{"archived":true}`, "task-updated", true},
		{"unarchived alone", http.MethodPatch, taskPath(id), `{"archived":false}`, "task-updated", false},
		{"archived with others", http.MethodPost, "/tasks/archive-done", ids, "task-updated", true},
		{"unarchived with others", http.MethodPost, "/tasks/unarchive", ids, "task-updated", false},
		{"deleted", http.MethodDelete, taskPath(id), "", "task-deleted", false},
		{"restored", http.MethodPatch, taskPath(id), `{"deleted":false}`, "task-updated", false},
	}
	for _, step := range steps {
		if rec := a.do(step.method, step.path, step.body); rec.Code >= http.StatusBadRequest {
			t.Fatalf("%s: %d %s", step.name, rec.Code, rec.Body)
		}
		event := c.next(t, step.event)
		if step.event == "task-deleted" {
			if want := fmt.Sprintf(`{"id":%q}`, id); event.data != want {
				t.Errorf("%s: sent %s, want %s", step.name, event.data, want)
			}
			continue
		}
		if got := event.tasks(t)[0]; got.ID != id || got.Prompt != "add a parser" || got.Archived != step.archived {
			t.Errorf("%s: sent %+v, want the whole task, archived %t", step.name, got, step.archived)
		}
	}

	withArchived := a.connect(t, "?include_archived=true", "")
	if got := withArchived.next(t, "snapshot").tasks(t); len(got) != 2 {
		t.Errorf("with the archived ones the snapshot holds %+v, want both tasks", got)
	}
}

// A client that comes back gets what it missed, in the same events, whichever
// way it names the last one it saw.
func TestTaskStream_ComingBack(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusDone, "")
	c := a.connect(t, "", "")
	last := c.next(t, "snapshot").id
	c.hangUp()
	wantReply(t, a.patch(id, `{"archived":true}`), http.StatusOK, "")
	wantReply(t, a.do(http.MethodDelete, taskPath(id), ""), http.StatusNoContent, "")

	for _, c := range []*boardClient{a.connect(t, "", last), a.connect(t, "?last_event_id="+url.QueryEscape(last), "")} {
		if got := c.next(t, "task-updated").tasks(t)[0]; !got.Archived {
			t.Errorf("sent %+v, want the archived task", got)
		}
		last = c.next(t, "task-deleted").id
		c.hangUp()
	}
	other := a.seed(t, store.TaskStatusBacklog, "")
	if got := a.connect(t, "", last).next(t, "task-updated").tasks(t)[0]; got.ID != other {
		t.Errorf("sent %+v, want only the task that is new since", got)
	}
}

// A client whose last event cannot be placed gets the whole board.
func TestTaskStream_SnapshotWhenTheGapIsUnknown(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	a := newAPI(t, folder)
	id := a.seed(t, store.TaskStatusBacklog, "")
	first := a.connect(t, "", "").next(t, "snapshot").id
	place := first[:strings.LastIndex(first, ":")+1]
	reopened := newAPI(t, folder)
	reopened.seed(t, store.TaskStatusBacklog, "")
	for name, tc := range map[string]struct {
		a    *api
		last string
	}{
		"no number":                   {a, place},
		"not a number":                {a, place + "x"},
		"before the first event":      {a, place + "-7"},
		"another opening of the data": {reopened, first},
	} {
		if got := tc.a.connect(t, "", tc.last).next(t, "snapshot").tasks(t); len(got) != 1 {
			t.Errorf("%s: the snapshot holds %+v, want the one task", name, got)
		}
	}
	for i := range 600 { // more than are kept
		a.rename(t, id, fmt.Sprint("title ", i))
	}
	a.connect(t, "", first).next(t, "snapshot")
}

// longestPause is longer than the server takes for anything it does by itself here. In a bubble of synctest it
// costs nothing.
const longestPause = 2 * waitLimit

// A page hears of every change to the workspace that it shows, whoever made it.
func TestTaskStream_TellsOfTheWorkspace(t *testing.T) {
	t.Parallel()
	a, there := newManagedAPI(t, t.TempDir()), lineartest.New(t, "ENG")
	a.reachLinear(there)
	task := a.createTask(t, "too long")
	page := a.connect(t, "", "")
	next := func(want ...string) {
		t.Helper()
		state := page.tells(t)
		for _, part := range want {
			if !strings.Contains(state, part) {
				t.Fatalf("the stream says of the workspace %s, want %s", state, part)
			}
		}
	}
	next(`"id":"`+a.ws+`"`, `"autoimplement":false`, `"autosubmit":false`, `"parallel_limit":3`, `"linear":false`)
	put := func(path, body string) {
		t.Helper()
		if rec := a.do(http.MethodPut, path, body); rec.Code >= http.StatusBadRequest {
			t.Fatalf("PUT %s: %d %s", path, rec.Code, rec.Body)
		}
	}
	put("/automation", `{"autoimplement":true,"autosubmit":true}`)
	next(`"autoimplement":true`, `"autosubmit":true`)
	a.h.StopImplementing(t.Context(), task)
	next(`"autoimplement":false`, `"autosubmit":true`)
	put("/api/env", `{"max_parallel_tasks":7}`)
	next(`"parallel_limit":7`)
	put("/api/workspaces/"+a.ws, `{"max_parallel":2,"workflow":"agent/impl"}`)
	next(`"parallel_limit":2`, `"workflow":"agent/impl"`)
	put("/api/linear", `{"key":"`+lineartest.Key+`"}`)
	next(`"linear":true`)
	wantReply(t, a.do(http.MethodDelete, "/api/linear", ""), http.StatusNoContent, "")
	next(`"linear":false`)
	a.r.definitions = t.TempDir()
	for _, made := range []struct{ all, body, one, workflow string }{
		{"/api/agents", `{"slug":"mine","title":"Mine","prompt_tmpl":"Do it."}`, "/api/agents/mine", "agent/mine"},
		{"/api/flows", `{"slug":"ours","name":"Ours","steps":[{"agent_slug":"impl"}]}`, "/api/flows/ours", "ours"},
	} {
		wantReply(t, a.do(http.MethodPost, made.all, made.body), http.StatusCreated, "")
		put("/api/workspaces/"+a.ws, `{"workflow":"`+made.workflow+`"}`)
		next(`"workflow":"` + made.workflow + `"`)
		wantReply(t, a.do(http.MethodDelete, made.one, ""), http.StatusNoContent, "")
		next(`"workflow":"implement"`)
	}
}

// A page hears nothing of a request that has left everything as it was.
func TestTaskStream_TellsOfTheWorkspaceOnce(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		a := newAPI(t)
		page := a.connect(t, "", "")
		page.tells(t)
		wantReply(t, a.do(http.MethodPut, "/automation", `{"autosubmit":false}`), http.StatusOK, "")
		synctest.Wait()
		select {
		case again := <-page.workspace:
			t.Errorf("the stream says again %s", again)
		default:
		}
	})
}

// A page hears when a part of the automation stops after an error, when its pause is over, and when it stops
// again.
func TestTaskStream_TellsWhichAutomationPauses(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		a := newAPI(t)
		a.seed(t, store.TaskStatusBacklog, "")
		page := a.connect(t, "", "")
		a.b.failSavesAfter(0)
		a.switchOn(t, "autoimplement")
		a.automate(t)
		for _, want := range []string{`{"name":"auto-promote","healthy":false,"failures":1,"retry_at":"`, `{"name":"auto-promote","healthy":true,"failures":1}`, `{"name":"auto-promote","healthy":false,"failures":2,"retry_at":"`} {
			said := page.tells(t)
			for !strings.Contains(said, want) {
				said = page.tells(t)
			}
		}
	})
}

// A person hears of the tasks of their organization only, as in the list.
func TestTaskStream_OfAnotherOrganizationIsHidden(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	create := func(org string) uuid.UUID {
		t.Helper()
		task, err := a.s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: org, OrgID: org})
		must(t, err)
		return task.ID
	}
	theirs, own := create("acme"), create("globex")
	a.signIn(t, "bob", "globex")
	c := a.connect(t, "", "")
	event := c.next(t, "snapshot")
	if got := event.tasks(t); len(got) != 1 || got[0].ID != own {
		t.Errorf("the snapshot holds %+v, want only the own task", got)
	}
	a.rename(t, theirs, "secret")
	a.rename(t, own, "open")
	for _, c := range []*boardClient{c, a.connect(t, "", event.id)} {
		if got := c.next(t, "task-updated").tasks(t)[0]; got.ID != own {
			t.Errorf("sent %+v, want only the own task", got)
		}
	}
}

// Whatever happens to a task of somebody else, its deletion included, is not
// heard of: not live, not after coming back, and not by its id.
func TestTaskStream_OfAnotherPersonIsHidden(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	create := func(owner string) uuid.UUID {
		t.Helper()
		task, err := a.s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: owner, CreatedBy: owner})
		must(t, err)
		return task.ID
	}
	theirs, own := create("alice"), create("bob")
	a.user = &auth.Identity{Sub: "bob"}
	c := a.connect(t, "", "")
	event := c.next(t, "snapshot")
	if strings.Contains(event.data, theirs.String()) {
		t.Errorf("the snapshot holds %s", event.data)
	}
	a.rename(t, theirs, "secret")
	must(t, a.s.DeleteTask(t.Context(), theirs, ""))
	must(t, a.s.DeleteTask(t.Context(), own, ""))
	for _, c := range []*boardClient{c, a.connect(t, "", event.id)} {
		if got := c.next(t, "task-deleted").data; !strings.Contains(got, own.String()) {
			t.Errorf("sent the deletion %s, want only that of the own task", got)
		}
	}
}

// A folder that is added to the workspace leaves its stream as it is.
func TestTaskStream_AnotherFolder(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	a := newManagedAPI(t, folder)
	id := a.seed(t, store.TaskStatusBacklog, "")
	c := a.connect(t, "", "")
	c.next(t, "snapshot")
	body := toJSON(t, map[string]any{"folders": []string{folder, t.TempDir()}})
	wantReply(t, a.do(http.MethodPut, "/api/workspaces/"+a.ws, body), http.StatusOK, "")
	a.rename(t, id, "still here")
	if got := c.next(t, "task-updated").tasks(t); !slices.ContainsFunc(got, func(e taskEntry) bool { return e.ID == id }) {
		t.Errorf("sent %+v, want the changed task", got)
	}
}

// TestTaskStream_TellsWhoWorks checks that a console hears of each agent that begins or ends in
// its workspace, and of none in another one, at a task that the person may not see or in a chat
// about it.
func TestTaskStream_TellsWhoWorks(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	theirs, err := a.s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "secret", CreatedBy: "alice"})
	must(t, err)
	made := a.do(http.MethodPost, "/agent/sessions", `{"focused_task":"`+theirs.ID.String()+`"}`)
	wantReply(t, made, http.StatusCreated, theirs.ID.String())
	about := decode[struct{ ID string }](t, made)
	a.user = &auth.Identity{Sub: "bob"}
	c := a.connect(t, "", "")
	next := func() string {
		t.Helper()
		select {
		case data := <-c.agents:
			return data
		case <-time.After(waitLimit):
			t.Fatal("the stream told of no agent")
			return ""
		}
	}
	if got := next(); got != "[]" {
		t.Errorf("at first there is %s", got)
	}
	a.r.AtWork().Begin(atwork.Piece{Kind: atwork.Note, ID: "other", Workspace: "another"}, store.SandboxActivityNote)
	a.r.AtWork().Begin(atwork.Piece{Kind: atwork.Task, ID: theirs.ID.String(), Workspace: a.ws}, store.SandboxActivityTitle)
	a.r.AtWork().Begin(atwork.Piece{Kind: atwork.Chat, ID: about.ID, Workspace: a.ws}, store.SandboxActivityAgentSession)
	end := a.r.AtWork().Begin(atwork.Piece{Kind: atwork.Note, ID: "n1", Name: "Monday", Workspace: a.ws}, store.SandboxActivityNote).End
	got := next()
	if !strings.HasPrefix(got, `[{"kind":"note","id":"n1","name":"Monday","activity":"note","started_at":"`) || strings.Count(got, `"kind"`) != 1 {
		t.Errorf("while an agent writes there is %s", got)
	}
	end()
	if got := next(); got != "[]" {
		t.Errorf("afterwards there is %s", got)
	}
}

// TestTaskStream_TellsWhatAnAgentDoes checks that a console hears what the agent of a task does,
// without a change of the task, and that one that connects after the end hears of no action.
func TestTaskStream_TellsWhatAnAgentDoes(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusInProgress, "").String()
	c := a.connect(t, "", "")
	_, seq, err := a.s.ListTasksAndSeq(t.Context(), nil, true)
	must(t, err)
	hears := func(c *boardClient, what string) {
		t.Helper()
		select {
		case data := <-c.agents:
			if !strings.Contains(data, what) {
				t.Errorf("the stream says %s, want %s", data, what)
			}
		case <-time.After(waitLimit):
			t.Fatalf("the stream says nothing, want %s", what)
		}
	}
	hears(c, "[]")
	elsewhere := a.r.AtWork().Begin(atwork.Piece{Kind: atwork.Task, ID: id, Workspace: "another"}, store.SandboxActivityImplementation)
	defer elsewhere.End()
	elsewhere.Does(atwork.Action{Tool: "Bash", On: "make", Since: time.Now()})
	work := a.r.AtWork().Begin(atwork.Piece{Kind: atwork.Task, ID: id, Workspace: a.ws}, store.SandboxActivityImplementation)
	hears(c, `"id":"`+id+`"`)
	work.Does(atwork.Action{Tool: "Read", On: "internal/week.go", Since: time.Date(2026, 12, 31, 8, 0, 0, 0, time.UTC)})
	hears(c, `"action":{"tool":"Read","on":"internal/week.go","since":"2026-12-31T08:00:00Z"}`)
	last := a.connect(t, "", "")
	hears(last, `"tool":"Read"`) // whoever comes later knows it too
	work.End()
	hears(c, "[]")
	hears(a.connect(t, "", ""), "[]")
	if _, now, err := a.s.ListTasksAndSeq(t.Context(), nil, true); err != nil || now != seq {
		t.Errorf("the store has gone from change %d to %d (%v), want none", seq, now, err)
	}
}
