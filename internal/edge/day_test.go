// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/runner/runnertest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// The person is told of their day once, at the time that they chose or soon after the
// computer is on, and not at all when there is nothing.
func TestMorning(t *testing.T) {
	synctest.Test(t, func(t *testing.T) { // begins on Saturday, 1 January 2000, at midnight UTC
		inZone(t, time.UTC)
		dir := t.TempDir()
		writeFile(t, filepath.Join(dir, ".env"), "")
		s, err := storetest.NewFileStore(t, filepath.Join(dir, "data"))
		if err != nil {
			t.Fatal(err)
		}
		r := &runnertest.MockRunner{EnvFilePath: filepath.Join(dir, ".env")}
		e := New(newHandler(t, workspacetest.One(t, dir, s, t.TempDir()), r, dir), emptyBook(t))
		var told []string
		e.agenda.crier = notice.NewCrier(func(_ context.Context, n notice.Notice) error {
			told = append(told, time.Now().Format("Mon 15:04")+" "+n.Title+": "+n.Text+" "+n.Path)
			return nil
		})
		put := func(path, body string) {
			t.Helper()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPut, path, strings.NewReader(body))
			rec := httptest.NewRecorder()
			if routes(e).ServeHTTP(rec, req); rec.Code != http.StatusNoContent {
				t.Fatalf("PUT %s: %d %s", path, rec.Code, rec.Body)
			}
		}
		// runs has the server run until a time of January, and says what the person hears.
		runs := func(day, hour int, want ...string) {
			t.Helper()
			told = nil
			ctx, stop := context.WithCancel(t.Context())
			ended := make(chan struct{})
			go func() { defer close(ended); e.agenda.mornings(ctx) }()
			time.Sleep(time.Until(time.Date(2000, 1, day, hour, 0, 0, 0, time.UTC)))
			stop()
			<-ended
			if !slices.Equal(told, want) {
				t.Errorf("until %d January, %d:00 the person hears %q, want %q", day, hour, told, want)
			}
		}
		for day := range 12 {
			start := time.Date(2000, 1, 1+day, 14, 0, 0, 0, time.UTC)
			if day == 4 { // On Wednesday there is nothing.
				continue
			}
			if _, err := e.agenda.book.Add(t.Context(), calendar.Entry{Title: "Review", Start: start, End: start.Add(time.Hour)}); err != nil {
				t.Fatal(err)
			}
		}

		runs(1, 12)
		put("/api/env", `{"notify_day":{"at":"08:30","days":[1,2,3,4,5]}}`)
		runs(3, 6)
		runs(3, 9, "Mon 08:30 Daily summary: 1 event at 14:00 /schedule")
		runs(5, 9, "Tue 08:30 Daily summary: 1 event at 14:00 /schedule") // It was started again on Monday, and says nothing on Wednesday.
		time.Sleep(26 * time.Hour)
		task, err := s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "add a parser"})
		if err != nil {
			t.Fatal(err)
		}
		if err := s.ForceUpdateTaskStatus(t.Context(), task.ID, store.TaskStatusFailed); err != nil {
			t.Fatal(err)
		}
		runs(6, 12, "Thu 11:00 Daily summary: 1 event at 14:00 · 1 thing waits for you /inbox")
		time.Sleep(25 * time.Hour)
		runs(7, 20) // It is too late on Friday.
		put("/api/env", `{"notify_day":{"at":""}}`)
		runs(12, 0)
	})
}

// inZone has the clock of the computer be in a zone until the test ends.
func inZone(t *testing.T, zone *time.Location) {
	t.Helper()
	before := time.Local
	time.Local = zone
	t.Cleanup(func() { time.Local = before })
}

func TestDayInALine(t *testing.T) {
	now := time.Date(2026, 12, 25, 9, 0, 0, 0, time.Local)
	at := func(hours int) calendar.PlannedEvent {
		start := now.Add(time.Duration(hours) * time.Hour)
		return calendar.PlannedEvent{Start: start, End: start.Add(2 * time.Hour)}
	}
	fair := calendar.PlannedEvent{AllDay: true}
	for want, c := range map[string]struct {
		events          []calendar.PlannedEvent
		waiting, landed int
	}{
		"":                              {},
		"1 event":                       {events: []calendar.PlannedEvent{fair}},
		"1 event at 11:00":              {events: []calendar.PlannedEvent{at(2)}},
		"3 events, the next at 10:00":   {events: []calendar.PlannedEvent{fair, at(-1), at(1)}},
		"1 thing waits for you":         {waiting: 1},
		"1 task merged since yesterday": {landed: 1},
		"1 event · 2 things wait for you · 4 tasks merged since yesterday": {
			events: []calendar.PlannedEvent{fair}, waiting: 2, landed: 4,
		},
	} {
		if got := dayText(c.events, c.waiting, c.landed, now); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}
