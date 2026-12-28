// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store_test

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/testenv/testdisk"
)

func storeIn(t *testing.T, dir string) *store.Store {
	t.Helper()
	s, err := storetest.NewFileStore(t, dir)
	must(t, err)
	return s
}

// ended creates a task with an event for each text, which has ended, so its events are packed
// into one file.
func ended(t *testing.T, s *store.Store, texts ...string) uuid.UUID {
	t.Helper()
	task, err := s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "p"})
	must(t, err)
	for _, text := range texts {
		must(t, s.InsertEvent(t.Context(), task.ID, store.EventTypeOutput, map[string]string{"result": text}))
	}
	must(t, s.ForceUpdateTaskStatus(t.Context(), task.ID, store.TaskStatusCancelled))
	s.WaitCompaction()
	return task.ID
}

// said returns the results in the events of a task.
func said(t *testing.T, s *store.Store, id uuid.UUID) (texts []string) {
	t.Helper()
	events, err := s.GetEvents(t.Context(), id)
	must(t, err)
	for _, e := range events {
		var data struct {
			Result string `json:"result"`
		}
		must(t, json.Unmarshal(e.Data, &data, jsonopt.Read))
		texts = append(texts, data.Result)
	}
	return texts
}

// A long answer of an agent neither hides the history of its task nor keeps the workspace
// closed, also when the task goes back to the backlog.
func TestHistory_WithALongEvent(t *testing.T) {
	dir := t.TempDir()
	s := storeIn(t, dir)
	long := strings.Repeat("x", 2<<20)
	id := ended(t, s, "first", long, "last")

	s = storeIn(t, dir)
	if got := said(t, s, id); len(got) != 3 || got[1] != long || got[2] != "last" {
		t.Fatalf("a task that has ended has %d of its 3 events", len(got))
	}
	must(t, s.ResetTaskForRetry(t.Context(), id, "p", false))

	s = storeIn(t, dir)
	if got := said(t, s, id); len(got) != 3 {
		t.Errorf("a task in the backlog has %d of its 3 events", len(got))
	}
	must(t, s.InsertEvent(t.Context(), id, store.EventTypeOutput, map[string]string{"result": "after"}))
	if events, err := s.GetEvents(t.Context(), id); err != nil || len(events) != 4 || events[3].ID != 4 {
		t.Errorf("a new event does not follow the others: %v", err)
	}
}

// A history that cannot be read is said to be so. It is there again once it can be read,
// whatever happened to the task meanwhile, and the other tasks are not concerned.
func TestHistory_ThatCannotBeRead(t *testing.T) {
	dir := t.TempDir()
	s := storeIn(t, dir)
	id, other := ended(t, s, "first", "second"), ended(t, s, "other")
	must(t, s.ResetTaskForRetry(t.Context(), id, "p", false))
	packed := filepath.Join(dir, id.String(), "traces", "compact.ndjson")
	must(t, os.Rename(packed, packed+".away"))
	must(t, os.Mkdir(packed, 0o700)) // nobody can read a folder like a file

	s = storeIn(t, dir)
	if task, err := s.GetTask(t.Context(), id); err != nil || task.Status != store.TaskStatusBacklog {
		t.Fatalf("the task is not there: %v", err)
	}
	if got := said(t, s, other); len(got) != 1 {
		t.Errorf("another task has %d of its events", len(got))
	}
	if events, err := s.GetEvents(t.Context(), id); err == nil {
		t.Errorf("the history has %d events and no error", len(events))
	}
	if page, err := s.GetEventsPage(t.Context(), id, 0, 10, nil); err == nil {
		t.Errorf("a page of the history has %d events and no error", len(page.Events))
	}
	if err := s.InsertEvent(t.Context(), id, store.EventTypeOutput, map[string]string{"result": "lost"}); err == nil {
		t.Error("an event was given a number that the history can have already")
	}
	must(t, s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusCancelled))
	s.WaitCompaction()

	must(t, os.Remove(packed))
	must(t, os.Rename(packed+".away", packed))
	if got := said(t, s, id); len(got) != 2 {
		t.Errorf("the history has %v, want its 2 events", got)
	}
}

// A program can print megabytes before it fails. The history has how that began and how it
// ended, and nothing less of what was said to an agent.
func TestHistory_ShortensWhatAProgramPrints(t *testing.T) {
	s := storeIn(t, t.TempDir())
	task, err := s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "p"})
	must(t, err)
	printed := "git commit: failed\n" + strings.Repeat("é", 2<<20) + "\nmain.go:7: unused"
	for _, e := range []struct {
		kind  store.EventType
		field string
		text  string
		kept  bool
	}{
		{store.EventTypeError, "error", printed, false},
		{store.EventTypeSystem, "result", printed, false},
		{store.EventTypeError, "error", strings.Repeat("x", 60<<10), true},
		{store.EventTypeMessage, "text", printed, true},
		{store.EventTypeOutput, "result", printed, true},
	} {
		must(t, s.InsertEvent(t.Context(), task.ID, e.kind, map[string]any{e.field: e.text, "turn": 7}))
		events, err := s.GetEvents(t.Context(), task.ID)
		must(t, err)
		var data map[string]any
		must(t, json.Unmarshal(events[len(events)-1].Data, &data, jsonopt.Read))
		got, _ := data[e.field].(string)
		if data["turn"] != 7. {
			t.Errorf("%s: the turn is %v", e.kind, data["turn"])
		}
		if e.kept {
			if got != e.text {
				t.Errorf("%s: %d of %d bytes are kept", e.kind, len(got), len(e.text))
			}
			continue
		}
		if len(got) > 65<<10 || !strings.HasPrefix(got, "git commit: failed\n") || !strings.HasSuffix(got, "\nmain.go:7: unused") || !strings.Contains(got, "4033 KB are left out") {
			t.Errorf("%s: %d bytes are kept, which begin with %.40q", e.kind, len(got), got)
		}
	}
}

// A loss of power takes neither a new task nor the history of one that has just ended, whose
// events are only in one file any more.
func TestStore_IsOnTheDisk(t *testing.T) {
	for file, of := range map[string]func(t *testing.T, s *store.Store) uuid.UUID{
		"task.json": func(t *testing.T, s *store.Store) uuid.UUID {
			task, err := s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "p"})
			must(t, err)
			return task.ID
		},
		"traces/compact.ndjson": func(t *testing.T, s *store.Store) uuid.UUID { return ended(t, s, "first", "second") },
	} {
		t.Run(file, func(t *testing.T) {
			dir := t.TempDir()
			testdisk.WantSynced(t, filepath.Join(dir, of(t, storeIn(t, dir)).String(), file))
		})
	}
}
