// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/pkg/authkit"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/store"
)

// A page size outside 1 to 200 is moved to the nearest allowed size.
func TestTaskRequest_ArchivedPageSizeIsClamped(t *testing.T) {
	a := newAPI(t)
	for range 201 {
		task, err := a.s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "old"})
		must(t, err)
		must(t, a.s.SetTaskArchived(t.Context(), task.ID, true))
	}
	for size, want := range map[string]int{"-5": 1, "0": 1, "7": 7, "5000": 200} {
		rec := a.do(http.MethodGet, "/api/tasks?include_archived=true&archived_page_size="+size, "")
		wantReply(t, rec, http.StatusOK, `"total_archived":201`)
		page := decode[struct {
			Tasks         []store.Task `json:"tasks"`
			HasMoreBefore bool         `json:"has_more_before"`
		}](t, rec)
		if len(page.Tasks) != want || !page.HasMoreBefore {
			t.Errorf("size %s: %d tasks, more = %v, want %d and more", size, len(page.Tasks), page.HasMoreBefore, want)
		}
	}
}

func TestTaskRequest_BatchRefusals(t *testing.T) {
	a := newAPI(t)
	many := `{"tasks":[` + strings.TrimSuffix(strings.Repeat(`{"prompt":"x"},`, 51), ",") + `]}`
	cases := []struct {
		name, body string
		code       int
		text       string
	}{
		{"malformed", `{`, http.StatusBadRequest, "invalid JSON"},
		{"too many", many, http.StatusBadRequest, "must not exceed 50 items"},
		{"blank prompt with ref", `{"tasks":[{"ref":"a","prompt":" "}]}`, http.StatusBadRequest, `ref "a": prompt is required`},
		{"blank prompt without ref", `{"tasks":[{"prompt":""}]}`, http.StatusBadRequest, `ref "<unnamed>": prompt is required`},
		{
			"harness by activity", `{"tasks":[{"prompt":"x"},{"prompt":"y","sandbox_by_activity":{"title":"claude"}}]}`,
			http.StatusBadRequest, `ref "<index 1>": "sandbox_by_activity" is no longer accepted`,
		},
		{
			"cycle names only its members",
			`{"tasks":[{"ref":"free","prompt":"x"},{"ref":"a","prompt":"x","depends_on_refs":["b"]},{"ref":"b","prompt":"x","depends_on_refs":["a"]}]}`,
			http.StatusUnprocessableEntity, `"cycle":["a","b"]`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wantReply(t, a.do(http.MethodPost, "/api/tasks/batch", tc.body), tc.code, tc.text)
		})
	}
	if tasks, _ := a.s.ListTasks(t.Context(), true); len(tasks) != 0 {
		t.Errorf("refused batches left %d tasks behind", len(tasks))
	}
}

// Tasks of a batch belong to the signed-in caller, and may depend on tasks that
// have dependencies of their own.
func TestTaskRequest_BatchRecordsOwnerAndOuterDependencies(t *testing.T) {
	a := newAPI(t)
	first := a.seed(t, store.TaskStatusBacklog, "")
	second, err := a.s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{
		Prompt: "after first", DependsOn: []string{first.String()},
	})
	must(t, err)
	body := `{"tasks":[{"prompt":"last","depends_on_refs":["` + second.ID.String() + `"]}]}`
	a.user = &authkit.Identity{Sub: "user-1", OrgID: "org-1"}
	rec := a.do(http.MethodPost, "/api/tasks/batch", body)
	wantReply(t, rec, http.StatusCreated, "")
	got := decode[struct {
		Tasks []store.Task `json:"tasks"`
	}](t, rec).Tasks
	if len(got) != 1 || got[0].CreatedBy != "user-1" || got[0].OrgID != "org-1" {
		t.Fatalf("created = %+v, want one task of user-1 in org-1", got)
	}
	if !slices.Equal(got[0].DependsOn, []string{second.ID.String()}) {
		t.Errorf("depends on %v, want %s", got[0].DependsOn, second.ID)
	}
}

func TestTaskRequest_InvalidFieldsAreRefused(t *testing.T) {
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusBacklog, "")
	wantReply(t, a.do(http.MethodPost, "/api/tasks", `{"prompt":"x","custom_pass_patterns":["("]}`),
		http.StatusBadRequest, "invalid custom_pass_pattern")
	wantReply(t, a.patch(id, `{"scheduled_at":"tomorrow"}`),
		http.StatusBadRequest, "invalid scheduled_at")
	wantReply(t, a.patch(id, `{"deleted":true}`),
		http.StatusBadRequest, "soft-delete uses DELETE")
	wantReply(t, a.do(http.MethodDelete, taskPath(id), `{"reason":`),
		http.StatusBadRequest, "invalid JSON")
	if got := a.task(t, id); got.ScheduledAt != nil {
		t.Errorf("scheduled_at = %v, want none", got.ScheduledAt)
	}
}

// Fields that are not part of a change keep their value.
func TestTaskRequest_PartialEditKeepsTheRest(t *testing.T) {
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusBacklog, "")
	patch := func(body string) *store.Task {
		t.Helper()
		wantReply(t, a.patch(id, body), http.StatusOK, id.String())
		return a.task(t, id)
	}
	patch(`{"custom_pass_patterns":["ok$"]}`)
	got := patch(`{"custom_fail_patterns":["bad$"]}`)
	if !slices.Equal(got.CustomPassPatterns, []string{"ok$"}) || !slices.Equal(got.CustomFailPatterns, []string{"bad$"}) {
		t.Errorf("patterns = %v and %v, want ok$ and bad$", got.CustomPassPatterns, got.CustomFailPatterns)
	}
	got = patch(`{"sandbox_by_activity":{"title":"claude"}}`)
	if got.SandboxByActivity[store.SandboxActivityTitle] != harness.Claude {
		t.Errorf("sandbox by activity = %v, want claude for title", got.SandboxByActivity)
	}
	if got.Prompt != "add a parser" {
		t.Errorf("prompt = %q, want it unchanged", got.Prompt)
	}
}

// Starting a task again continues its session unless a fresh start was asked
// for, and a fresh start removes the old worktrees.
func TestTaskRequest_RetryAndStart(t *testing.T) {
	for _, tc := range []struct {
		name, retry string
		session     string
		cleanups    int
	}{
		{"resume", `{"status":"backlog"}`, "sess-1", 0},
		{"fresh start", `{"status":"backlog","fresh_start":true}`, "", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newAPI(t)
			id := a.seed(t, store.TaskStatusFailed, "sess-1")
			must(t, a.s.UpdateTaskWorktrees(t.Context(), id, map[string]string{"/repo": "/wt"}, "task/x"))
			wantReply(t, a.patch(id, tc.retry), http.StatusOK, `"status":"backlog"`)
			if n := len(a.r.CleanupWorktreesCalls); n != tc.cleanups {
				t.Errorf("worktree cleanups = %d, want %d", n, tc.cleanups)
			}
			wantReply(t, a.patch(id, `{"status":"in_progress"}`), http.StatusOK, `"status":"in_progress"`)
			if run, _ := a.r.run(id); run.session != tc.session {
				t.Errorf("started with session %q, want %q", run.session, tc.session)
			}
		})
	}
}

// Moving a running task by hand records who moved it.
func TestTaskRequest_StatusChangeIsRecorded(t *testing.T) {
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusInProgress, "")
	wantReply(t, a.patch(id, `{"status":"waiting"}`), http.StatusOK, `"status":"waiting"`)
	if !a.hasEvent(t, id, store.EventTypeStateChange, `"to":"waiting"`) {
		t.Error("no state change event for the move to waiting")
	}
}

// A test run does not count against the limit for ordinary tasks, so it starts
// even when no slot is free.
func TestTaskRequest_TestRunStartsWithoutAFreeSlot(t *testing.T) {
	a := newAPI(t)
	a.seed(t, store.TaskStatusInProgress, "")
	id := a.seed(t, store.TaskStatusBacklog, "sess-1")

	start := func() *httptest.ResponseRecorder {
		return a.patch(id, `{"status":"in_progress"}`)
	}
	wantReply(t, start(), http.StatusConflict, "max concurrent tasks (1) reached")
	must(t, a.s.UpdateTaskTestRun(t.Context(), id, true, ""))
	wantReply(t, start(), http.StatusOK, `"status":"in_progress"`)
	if run, _ := a.r.run(id); run.session != "sess-1" {
		t.Errorf("started with session %q, want sess-1", run.session)
	}
}

// Deleting or cancelling a task removes its worktrees.
func TestTaskRequest_RemovalCleansWorktrees(t *testing.T) {
	for name, remove := range map[string]func(*api, uuid.UUID) *httptest.ResponseRecorder{
		"delete": func(a *api, id uuid.UUID) *httptest.ResponseRecorder {
			return a.do(http.MethodDelete, taskPath(id), "")
		},
		"cancel": func(a *api, id uuid.UUID) *httptest.ResponseRecorder {
			return a.patch(id, `{"status":"cancelled"}`)
		},
	} {
		t.Run(name, func(t *testing.T) {
			a := newAPI(t)
			id := a.seed(t, store.TaskStatusWaiting, "")
			must(t, a.s.UpdateTaskWorktrees(t.Context(), id, map[string]string{"/repo": "/wt"}, "task/x"))
			if rec := remove(a, id); rec.Code/100 != 2 {
				t.Fatalf("status = %d (body %s)", rec.Code, rec.Body)
			}
			if !slices.Equal(a.r.CleanupWorktreesCalls, []uuid.UUID{id}) {
				t.Errorf("cleaned worktrees of %v, want %s", a.r.CleanupWorktreesCalls, id)
			}
		})
	}
}

func TestTaskRequest_EventFilters(t *testing.T) {
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusBacklog, "")
	for _, typ := range []store.EventType{store.EventTypeSystem, store.EventTypeError} {
		must(t, a.s.InsertEvent(t.Context(), id, typ, map[string]string{"x": "y"}))
	}
	// Empty entries in the filter are ignored; a filter of only empty entries
	// is no filter.
	for query, want := range map[string]int{"types=,system,": 1, "types=system,error": 2, "types=,": 2, "types=output": 0} {
		rec := a.get(id, "/events?"+query)
		wantReply(t, rec, http.StatusOK, `"events":[`)
		if got := decode[store.EventsPage](t, rec); len(got.Events) != want {
			t.Errorf("%s: %d events, want %d", query, len(got.Events), want)
		}
	}
}
