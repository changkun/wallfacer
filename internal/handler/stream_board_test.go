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
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/auth"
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
	counts chan string // what the events said that count the tasks of all workspaces
	// previews is what the events said of the previews.
	previews chan string
	wrong    chan string // and of production
	team     chan string // and of the board of the team
	rules    chan string // and of the rules of the organization
	projects chan string // and of the projects
	hangUp   func()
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
	c := &boardClient{events: make(chan boardEvent, 1024), counts: make(chan string, 1024), previews: make(chan string, 1024), wrong: make(chan string, 1024), team: make(chan string, 1024), rules: make(chan string, 1024), projects: make(chan string, 1024)}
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
				case "counts":
					c.counts <- event.data
				case "previews":
					c.previews <- event.data
				case "production":
					c.wrong <- event.data
				case "team":
					c.team <- event.data
				case "rules":
					c.rules <- event.data
				case "projects":
					c.projects <- event.data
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
