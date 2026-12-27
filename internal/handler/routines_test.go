// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/schedule"
	"latere.ai/x/wallfacer/internal/store"
)

// patchRoutine is a small test helper that fires PATCH
// …/routines/{id}/schedule with the given body. Mirrors the shape the
// real HTTP client will send, including the {id} path value wiring.
func patchRoutine(t *testing.T, h *Board, id uuid.UUID, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body, jsonopt.Write)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	req := httptest.NewRequest(http.MethodPatch, "/api/routines/"+id.String()+"/schedule", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.SetPathValue("id", id.String())
	rec := httptest.NewRecorder()
	h.UpdateRoutineSchedule(rec, req)
	return rec
}

func postRoutine(t *testing.T, h *Board, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body, jsonopt.Write)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/routines", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.CreateRoutine(rec, req)
	return rec
}

func TestCreateRoutine_Valid(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	rec := postRoutine(t, h, map[string]any{
		"prompt":           "daily triage",
		"interval_minutes": 15,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", rec.Code, rec.Body.String())
	}
	var resp RoutineResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Kind != store.TaskKindRoutine {
		t.Fatalf("kind = %q, want routine", resp.Kind)
	}
	if resp.RoutineIntervalSeconds != 15*60 {
		t.Fatalf("interval = %d, want %d", resp.RoutineIntervalSeconds, 15*60)
	}
	if !resp.RoutineEnabled {
		t.Fatalf("expected enabled by default")
	}

	// Card is materialized in the store.
	got, err := h.store.GetTask(context.Background(), resp.ID)
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	if got.Status != store.TaskStatusBacklog {
		t.Fatalf("routine card status = %q, want backlog", got.Status)
	}
}

func TestCreateRoutine_AcceptsSpawnFlow(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	rec := postRoutine(t, h, map[string]any{
		"prompt":           "implement routine",
		"interval_minutes": 30,
		"spawn_flow":       "implement",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", rec.Code, rec.Body.String())
	}
	var resp RoutineResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &resp, jsonopt.Read)
	if resp.RoutineSpawnFlow != "implement" {
		t.Fatalf("spawn flow = %q, want implement", resp.RoutineSpawnFlow)
	}
	// Persisted task carries the flow slug.
	got, err := h.store.GetTask(context.Background(), resp.ID)
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	if got.RoutineSpawnFlow != "implement" {
		t.Fatalf("stored RoutineSpawnFlow = %q, want implement", got.RoutineSpawnFlow)
	}
}

func TestCreateRoutine_RejectsUnknownSpawnFlow(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	rec := postRoutine(t, h, map[string]any{
		"prompt":           "bogus",
		"interval_minutes": 5,
		"spawn_flow":       "no-such-flow",
	})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422; body=%s", rec.Code, rec.Body.String())
	}
}

func TestCreateRoutine_RejectsEmptyPrompt(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	rec := postRoutine(t, h, map[string]any{
		"interval_minutes": 10,
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}
}

func TestCreateRoutine_RejectsShortInterval(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	rec := postRoutine(t, h, map[string]any{
		"prompt":           "too fast",
		"interval_minutes": 0,
	})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422; body=%s", rec.Code, rec.Body.String())
	}
}

func TestCreateRoutine_RejectsUnknownSpawnKind(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	rec := postRoutine(t, h, map[string]any{
		"prompt":           "evil",
		"interval_minutes": 5,
		"spawn_kind":       "planning",
	})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422; body=%s", rec.Code, rec.Body.String())
	}
}

func TestListRoutines_FiltersByKind(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()

	_, _ = h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "normal", Timeout: 10})
	routine, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
		Prompt:                 "routine",
		Timeout:                10,
		Kind:                   store.TaskKindRoutine,
		RoutineIntervalSeconds: 3600,
		RoutineEnabled:         true,
	})

	req := httptest.NewRequest(http.MethodGet, "/api/routines", nil)
	rec := httptest.NewRecorder()
	h.ListRoutines(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var resp struct {
		Routines []RoutineResponse `json:"routines"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp, jsonopt.Read)
	if len(resp.Routines) != 1 {
		t.Fatalf("got %d routines, want 1", len(resp.Routines))
	}
	if resp.Routines[0].ID != routine.ID {
		t.Fatalf("got %s, want %s", resp.Routines[0].ID, routine.ID)
	}
}

func TestUpdateRoutineSchedule_ChangesInterval(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()

	routine, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
		Prompt:                 "r",
		Timeout:                10,
		Kind:                   store.TaskKindRoutine,
		RoutineIntervalSeconds: 600,
		RoutineEnabled:         true,
	})

	rec := patchRoutine(t, h, routine.ID, map[string]any{"interval_minutes": 30})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	got, _ := h.store.GetTask(ctx, routine.ID)
	if got.RoutineIntervalSeconds != 30*60 {
		t.Fatalf("interval = %d, want %d", got.RoutineIntervalSeconds, 30*60)
	}
}

func TestUpdateRoutineSchedule_TogglesEnabledClearsNextRun(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()

	routine, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
		Prompt:                 "r",
		Timeout:                10,
		Kind:                   store.TaskKindRoutine,
		RoutineIntervalSeconds: 3600,
		RoutineEnabled:         true,
	})
	// Seed a next-run so we can observe it being cleared on disable.
	future := routine.CreatedAt.Add(time.Hour)
	_ = h.store.UpdateRoutineNextRun(ctx, routine.ID, &future)

	rec := patchRoutine(t, h, routine.ID, map[string]any{"enabled": false})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	got, _ := h.store.GetTask(ctx, routine.ID)
	if got.RoutineEnabled {
		t.Fatalf("expected disabled")
	}
	if got.RoutineNextRun != nil {
		t.Fatalf("expected RoutineNextRun cleared, got %v", got.RoutineNextRun)
	}
}

func TestUpdateRoutineSchedule_RejectsShortInterval(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()

	routine, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
		Prompt: "r", Timeout: 10, Kind: store.TaskKindRoutine,
		RoutineIntervalSeconds: 600, RoutineEnabled: true,
	})

	rec := patchRoutine(t, h, routine.ID, map[string]any{"interval_minutes": 0})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422; body=%s", rec.Code, rec.Body.String())
	}
}

func TestUpdateRoutineSchedule_UnknownID(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	rec := patchRoutine(t, h, uuid.New(), map[string]any{"enabled": false})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body=%s", rec.Code, rec.Body.String())
	}
}

func TestUpdateRoutineSchedule_RejectsNonRoutine(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	normal, _ := h.store.CreateTaskWithOptions(context.Background(), store.TaskCreateOptions{Prompt: "x", Timeout: 5})
	rec := patchRoutine(t, h, normal.ID, map[string]any{"enabled": false})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422; body=%s", rec.Code, rec.Body.String())
	}
}

func TestTriggerRoutine_AcceptsAndWritesEvent(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()

	routine, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
		Prompt: "r", Timeout: 10, Kind: store.TaskKindRoutine,
		RoutineIntervalSeconds: 600, RoutineEnabled: true,
	})

	req := httptest.NewRequest(http.MethodPost, "/api/routines/"+routine.ID.String()+"/trigger", nil)
	req.SetPathValue("id", routine.ID.String())
	rec := httptest.NewRecorder()
	h.TriggerRoutine(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202; body=%s", rec.Code, rec.Body.String())
	}

	// Event trail should contain a system:routine:triggered entry.
	events, err := h.store.GetEvents(ctx, routine.ID)
	if err != nil {
		t.Fatalf("GetEvents: %v", err)
	}
	found := false
	for _, e := range events {
		if e.EventType == store.EventTypeSystem {
			var payload map[string]any
			if err := json.Unmarshal(e.Data, &payload, jsonopt.Read); err == nil && payload["kind"] == "routine:triggered" {
				found = true
				break
			}
		}
	}
	if !found {
		t.Fatalf("expected routine:triggered system event, got %+v", events)
	}
}

func TestTriggerRoutine_UnknownID(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	req := httptest.NewRequest(http.MethodPost, "/api/routines/"+uuid.New().String()+"/trigger", nil)
	req.SetPathValue("id", uuid.New().String())
	rec := httptest.NewRecorder()
	h.TriggerRoutine(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body=%s", rec.Code, rec.Body.String())
	}
}

var weekdaysAtNine = schedule.Daily{At: "09:00", Days: []time.Weekday{1, 2, 3, 4, 5}, Zone: "Europe/Berlin"}

func TestRoutineRunsAtATimeOfDay(t *testing.T) {
	h := newTestHandler(t)
	rec := postRoutine(t, h, map[string]any{"prompt": "report", "spawn_flow": "implement", "daily": weekdaysAtNine})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create answers %d: %s", rec.Code, rec.Body)
	}
	var made RoutineResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &made, jsonopt.Read); err != nil {
		t.Fatal(err)
	}
	if made.RoutineDaily == nil || !reflect.DeepEqual(*made.RoutineDaily, weekdaysAtNine) || made.RoutineIntervalSeconds != 0 {
		t.Fatalf("the routine is %+v", made)
	}

	change := func(body map[string]any) store.Task {
		t.Helper()
		if rec := patchRoutine(t, h, made.ID, body); rec.Code != http.StatusOK {
			t.Fatalf("%v answers %d: %s", body, rec.Code, rec.Body)
		}
		got, err := h.store.GetTask(t.Context(), made.ID)
		if err != nil {
			t.Fatal(err)
		}
		return *got
	}
	if got := change(map[string]any{"interval_minutes": 30}); got.RoutineDaily != nil || got.RoutineIntervalSeconds != 1800 {
		t.Errorf("after an interval was chosen: %+v, %d s", got.RoutineDaily, got.RoutineIntervalSeconds)
	}
	if got := change(map[string]any{"daily": weekdaysAtNine}); got.RoutineDaily == nil || got.RoutineIntervalSeconds != 0 {
		t.Errorf("after a time was chosen: %+v, %d s", got.RoutineDaily, got.RoutineIntervalSeconds)
	}
}

// A time that was over when it was chosen, or while the routine was paused, was not
// missed.
func TestRoutineIsNotDueForATimeBeforeItWasChosen(t *testing.T) {
	h := newTestHandler(t)
	ctx := t.Context()
	hourAgo := schedule.Daily{At: time.Now().UTC().Add(-time.Hour).Format("15:04"), Zone: "UTC"}
	yesterday := time.Now().Add(-24 * time.Hour)
	for name, changes := range map[string][]map[string]any{
		"the time is chosen":         {{"daily": hourAgo}},
		"the routine is switched on": {{"enabled": false}, {"enabled": true}},
	} {
		routine, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
			Prompt: "report", Kind: store.TaskKindRoutine, RoutineDaily: &hourAgo, RoutineEnabled: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := h.store.UpdateRoutineLastFiredAt(ctx, routine.ID, &yesterday); err != nil {
			t.Fatal(err)
		}
		due := func() bool {
			got, err := h.store.GetTask(ctx, routine.ID)
			if err != nil {
				t.Fatal(err)
			}
			return timesOf(*got).due(time.Now())
		}
		if !due() {
			t.Fatal("a run that was missed an hour ago is not due")
		}
		for _, change := range changes {
			patchRoutine(t, h, routine.ID, change)
		}
		if due() {
			t.Errorf("a run of an hour ago is due after %s", name)
		}
	}
}

func TestRoutineRefusesTimesThatMakeNoSense(t *testing.T) {
	h := newTestHandler(t)
	for name, c := range map[string]struct {
		times map[string]any
		code  string
	}{
		"none":         {map[string]any{}, "routine_times"},
		"both":         {map[string]any{"interval_minutes": 5, "daily": weekdaysAtNine}, "routine_times"},
		"no such time": {map[string]any{"daily": map[string]any{"at": "25:00", "zone": "UTC"}}, "routine_time_of_day"},
		"no such zone": {map[string]any{"daily": map[string]any{"at": "09:00", "zone": "Mars/Base"}}, "routine_time_of_day"},
		"too often":    {map[string]any{"interval_minutes": 0}, "routine_interval_too_short"},
	} {
		body := map[string]any{"prompt": "report", "spawn_flow": "implement"}
		maps.Copy(body, c.times)
		if rec := postRoutine(t, h, body); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), c.code) {
			t.Errorf("%s: %d %s, want %s", name, rec.Code, rec.Body, c.code)
		}
	}
}

func TestListRoutineRuns(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	// Two days from now nothing depends on the time at which the test runs.
	year, month, day := time.Now().In(berlin).Date()
	midnight := func(days int) time.Time { return time.Date(year, month, day+2+days, 0, 0, 0, 0, berlin) }
	for title, times := range map[string]map[string]any{
		"every day":  {"daily": schedule.Daily{At: "09:00", Zone: "Europe/Berlin"}},
		"on one":     {"daily": schedule.Daily{At: "10:30", Zone: "Europe/Berlin", Days: []time.Weekday{midnight(1).Weekday()}}},
		"every hour": {"interval_minutes": 60},
		"paused":     {"daily": schedule.Daily{At: "08:00", Zone: "Europe/Berlin"}, "enabled": false},
	} {
		times["title"], times["prompt"] = title, title
		if rec := postRoutine(t, h, times); rec.Code != http.StatusCreated {
			t.Fatalf("%s: %s", title, rec.Body)
		}
	}
	titles := map[uuid.UUID]string{}
	for _, task := range h.store.TasksForPrincipal(t.Context(), nil, false) {
		titles[task.ID] = task.Title
	}

	ask := func(from, to time.Time) *httptest.ResponseRecorder {
		query := url.Values{"from": {from.Format(time.RFC3339)}, "to": {to.Format(time.RFC3339)}}
		return callRoute(t, h.ListRoutineRuns, http.MethodGet, "/api/routines/runs?"+query.Encode(), "")
	}
	rec := ask(midnight(0), midnight(3))
	var got routineRuns
	if err := json.Unmarshal(rec.Body.Bytes(), &got, jsonopt.Read); err != nil {
		t.Fatalf("%v: %s", err, rec.Body)
	}
	at := map[string][]string{}
	for i, run := range got.Runs {
		if i > 0 && run.At.Before(got.Runs[i-1].At) {
			t.Errorf("run %d comes before the one in front of it", i)
		}
		if hour := run.At.In(berlin); titles[run.Routine] != "every hour" {
			at[titles[run.Routine]] = append(at[titles[run.Routine]], hour.Format("02 15:04"))
		} else if at["every hour"] = append(at["every hour"], hour.Format("02")); hour.Hour() != 0 {
			t.Errorf("the first run of a day is at %s", hour)
		}
	}
	date := func(days int) string { return midnight(days).Format("02") }
	if want := map[string][]string{
		"every day":  {date(0) + " 09:00", date(1) + " 09:00", date(2) + " 09:00"},
		"on one":     {date(1) + " 10:30"},
		"every hour": {date(0), date(1), date(2)},
	}; !reflect.DeepEqual(at, want) {
		t.Errorf("got %v, want %v", at, want)
	}

	// What is over does not come again, and the first one is after now.
	for _, run := range func() []routineRun {
		var today routineRuns
		if err := json.Unmarshal(ask(time.Now().Add(-48*time.Hour), time.Now().Add(24*time.Hour)).Body.Bytes(), &today, jsonopt.Read); err != nil {
			t.Fatal(err)
		}
		return today.Runs
	}() {
		if run.At.Before(time.Now().Add(-time.Minute)) {
			t.Errorf("a run is listed for %s, which is over", run.At)
		}
	}
	for name, rec := range map[string]*httptest.ResponseRecorder{
		"backwards": ask(midnight(1), midnight(0)), "too long": ask(midnight(0), midnight(101)),
		"without times": callRoute(t, h.ListRoutineRuns, http.MethodGet, "/api/routines/runs", ""),
	} {
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "routine_runs_range") {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
}
