// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
)

// seedPart gives a task a part that is in the given status.
func (a *api) seedPart(t *testing.T, lead uuid.UUID, name string, status store.TaskStatus, after ...uuid.UUID) uuid.UUID {
	t.Helper()
	opts := store.TaskCreateOptions{
		Title: name, Prompt: "the work of " + name, Kind: store.TaskKindPart, Part: &store.Part{Lead: lead, Name: name, Reads: true},
	}
	for _, before := range after {
		opts.DependsOn = append(opts.DependsOn, before.String())
	}
	part, err := a.s.CreateTaskWithOptions(t.Context(), opts)
	must(t, err)
	if status != store.TaskStatusBacklog {
		must(t, a.s.ForceUpdateTaskStatus(t.Context(), part.ID, status))
	}
	return part.ID
}

// nextPart returns the next event about parts, which has to have the given name.
func (c *boardClient) nextPart(t *testing.T, name string) boardEvent {
	t.Helper()
	select {
	case event := <-c.parts:
		if event.name != name {
			t.Fatalf("the stream sent %+v, want %s", event, name)
		}
		return event
	case <-time.After(waitLimit):
		t.Fatalf("no event, want %s", name)
	}
	return boardEvent{}
}

// Whatever lists or counts tasks has no part of one. By its ID a part is there.
func TestParts_NoAnswerListsThem(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	lead := a.seed(t, store.TaskStatusWaiting, "sess-1")
	var parts []uuid.UUID
	for name, status := range map[string]store.TaskStatus{
		"queued": store.TaskStatusBacklog, "blocked": store.TaskStatusWaiting, "failed": store.TaskStatusFailed, "finished": store.TaskStatusDone,
	} {
		parts = append(parts, a.seedPart(t, lead, name, status))
	}
	const text = "the work of"
	for _, path := range []string{
		"/tasks", "/tasks?include_archived=true", "/tasks/search?q=work", "/tasks/summaries", "/tasks/behind", "/tasks/sizes",
		"/tasks/to-look-at", "/tasks/archived", "/tasks/deleted", "/graph", "/api/inbox",
	} {
		rec := a.do(http.MethodGet, path, "")
		wantReply(t, rec, http.StatusOK, "")
		for _, part := range parts {
			if body := rec.Body.String(); strings.Contains(body, part.String()) || strings.Contains(body, text) {
				t.Errorf("GET %s has a part: %s", path, body)
			}
		}
	}
	for _, path := range []string{"/api/debug/runtime", "/api/debug/health"} {
		if body := a.do(http.MethodGet, path, "").Body.String(); strings.Contains(body, `"backlog":1`) || !strings.Contains(body, `"waiting":1`) {
			t.Errorf("GET %s counts parts: %s", path, body)
		}
	}
	page := a.connect(t, "", "")
	if got := <-page.counts; !strings.Contains(got, `"in_progress":1,"waiting":0`) {
		t.Errorf("counted are %s, want the one task, at work while a part goes on", got)
	}
	wantReply(t, a.do(http.MethodGet, taskPath(parts[0]), ""), http.StatusOK, `"lead":"`+lead.String()+`"`)
}

// A page gets the parts beside the tasks and hears of what happens to them, so that it can show
// them where it shows the task.
func TestTaskStream_TellsOfParts(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	old := a.seedArchived(t, "old")[0]
	a.seedPart(t, old, "forgotten", store.TaskStatusDone)
	lead := a.seed(t, store.TaskStatusWaiting, "")
	first := a.seedPart(t, lead, "first", store.TaskStatusBacklog)
	last := a.seedPart(t, lead, "last", store.TaskStatusBacklog, first)

	c := a.connect(t, "", "")
	if got := c.next(t, "snapshot").tasks(t); len(got) != 1 || got[0].ID != lead {
		t.Errorf("the snapshot holds %+v, want the task alone", got)
	}
	event := c.nextPart(t, "parts")
	if got := event.tasks(t); len(got) != 2 || got[0].ID != first || got[1].ID != last || event.id != "" {
		t.Errorf("the page got the parts %+v with the id %q, want both in their order and no id", got, event.id)
	}

	must(t, a.s.ForceUpdateTaskStatus(t.Context(), first, store.TaskStatusDone))
	if got := c.nextPart(t, "part-updated"); got.tasks(t)[0].ID != first || got.id == "" {
		t.Errorf("sent %+v, want the part with an id", got)
	}
	if got := c.next(t, "task-updated"); !strings.Contains(got.data, `"parts":{"all":2,"done":1,"going":1`) {
		t.Errorf("sent %s, want the count of the parts", got.data)
	}

	wantReply(t, a.patch(old, `{"archived":false}`), http.StatusOK, "")
	c.next(t, "task-updated")
	if got := c.nextPart(t, "part-updated"); !strings.Contains(got.data, `"forgotten"`) {
		t.Errorf("sent %s, want the part of the task that is back", got.data)
	}
}
