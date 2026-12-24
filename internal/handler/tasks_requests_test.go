// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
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
	h, s, _ := newStubHandler(t, newStubRunner())
	for range 201 {
		task, err := s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "old"})
		if err != nil {
			t.Fatal(err)
		}
		if err := s.SetTaskArchived(t.Context(), task.ID, true); err != nil {
			t.Fatal(err)
		}
	}
	for size, want := range map[string]int{"-5": 1, "0": 1, "7": 7, "5000": 200} {
		rec := serve(h.ListTasks, http.MethodGet, "/?include_archived=true&archived_page_size="+size, "", "")
		wantReply(t, rec, http.StatusOK, `"total_archived":201`)
		page := decodeReply[struct {
			Tasks         []store.Task `json:"tasks"`
			HasMoreBefore bool         `json:"has_more_before"`
		}](t, rec)
		if len(page.Tasks) != want || !page.HasMoreBefore {
			t.Errorf("size %s: %d tasks, more = %v, want %d and more", size, len(page.Tasks), page.HasMoreBefore, want)
		}
	}
}

func TestTaskRequest_BatchRefusals(t *testing.T) {
	h, s, _ := newStubHandler(t, newStubRunner())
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
			wantReply(t, serve(h.BatchCreateTasks, http.MethodPost, "/", tc.body, ""), tc.code, tc.text)
		})
	}
	if tasks, _ := s.ListTasks(t.Context(), true); len(tasks) != 0 {
		t.Errorf("refused batches left %d tasks behind", len(tasks))
	}
}

// Tasks of a batch belong to the signed-in caller, and may depend on tasks that
// have dependencies of their own.
func TestTaskRequest_BatchRecordsOwnerAndOuterDependencies(t *testing.T) {
	h, s, _ := newStubHandler(t, newStubRunner())
	first := seedTaskIn(t, s, store.TaskStatusBacklog, "")
	second, err := s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{
		Prompt: "after first", DependsOn: []string{first.String()},
	})
	if err != nil {
		t.Fatal(err)
	}
	body := `{"tasks":[{"prompt":"last","depends_on_refs":["` + second.ID.String() + `"]}]}`
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)), &authkit.Identity{Sub: "user-1", OrgID: "org-1"})
	rec := httptest.NewRecorder()
	h.BatchCreateTasks(rec, req)
	wantReply(t, rec, http.StatusCreated, "")
	got := decodeReply[struct {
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
	h, s, _ := newStubHandler(t, newStubRunner())
	id := seedTaskIn(t, s, store.TaskStatusBacklog, "")
	wantReply(t, serve(h.CreateTask, http.MethodPost, "/", `{"prompt":"x","custom_pass_patterns":["("]}`, ""),
		http.StatusBadRequest, "invalid custom_pass_pattern")
	wantReply(t, serve(idCall(h.UpdateTask, id), http.MethodPatch, "/", `{"scheduled_at":"tomorrow"}`, ""),
		http.StatusBadRequest, "invalid scheduled_at")
	wantReply(t, serve(idCall(h.UpdateTask, id), http.MethodPatch, "/", `{"deleted":true}`, ""),
		http.StatusBadRequest, "soft-delete uses DELETE")
	wantReply(t, serve(idCall(h.DeleteTask, id), http.MethodDelete, "/", `{"reason":`, ""),
		http.StatusBadRequest, "invalid JSON")
	if got := mustTask(t, s, id); got.ScheduledAt != nil {
		t.Errorf("scheduled_at = %v, want none", got.ScheduledAt)
	}
}

// Fields that are not part of a change keep their value.
func TestTaskRequest_PartialEditKeepsTheRest(t *testing.T) {
	h, s, _ := newStubHandler(t, newStubRunner())
	id := seedTaskIn(t, s, store.TaskStatusBacklog, "")
	patch := func(body string) *store.Task {
		t.Helper()
		wantReply(t, serve(idCall(h.UpdateTask, id), http.MethodPatch, "/", body, ""), http.StatusOK, id.String())
		return mustTask(t, s, id)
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
			r := newStubRunner()
			h, s, _ := newStubHandler(t, r)
			id := seedTaskIn(t, s, store.TaskStatusFailed, "sess-1")
			if err := s.UpdateTaskWorktrees(t.Context(), id, map[string]string{"/repo": "/wt"}, "task/x"); err != nil {
				t.Fatal(err)
			}
			wantReply(t, serve(idCall(h.UpdateTask, id), http.MethodPatch, "/", tc.retry, ""), http.StatusOK, `"status":"backlog"`)
			if n := len(r.CleanupWorktreesCalls); n != tc.cleanups {
				t.Errorf("worktree cleanups = %d, want %d", n, tc.cleanups)
			}
			wantReply(t, serve(idCall(h.UpdateTask, id), http.MethodPatch, "/", `{"status":"in_progress"}`, ""), http.StatusOK, `"status":"in_progress"`)
			if got, _ := r.runSessions.Load(id); got != tc.session {
				t.Errorf("started with session %q, want %q", got, tc.session)
			}
		})
	}
}

// Moving a running task by hand records who moved it.
func TestTaskRequest_StatusChangeIsRecorded(t *testing.T) {
	h, s, _ := newStubHandler(t, newStubRunner())
	id := seedTaskIn(t, s, store.TaskStatusInProgress, "")
	wantReply(t, serve(idCall(h.UpdateTask, id), http.MethodPatch, "/", `{"status":"waiting"}`, ""), http.StatusOK, `"status":"waiting"`)
	if !hasEventText(t, s, id, store.EventTypeStateChange, `"to":"waiting"`) {
		t.Error("no state change event for the move to waiting")
	}
}

// A test run does not count against the limit for ordinary tasks, so it starts
// even when no slot is free.
func TestTaskRequest_TestRunStartsWithoutAFreeSlot(t *testing.T) {
	r := newStubRunner()
	h, s, _ := newStubHandler(t, r)
	seedTaskIn(t, s, store.TaskStatusInProgress, "")
	id := seedTaskIn(t, s, store.TaskStatusBacklog, "sess-1")

	start := func() *httptest.ResponseRecorder {
		return serve(idCall(h.UpdateTask, id), http.MethodPatch, "/", `{"status":"in_progress"}`, "")
	}
	wantReply(t, start(), http.StatusConflict, "max concurrent tasks (1) reached")
	if err := s.UpdateTaskTestRun(t.Context(), id, true, ""); err != nil {
		t.Fatal(err)
	}
	wantReply(t, start(), http.StatusOK, `"status":"in_progress"`)
	if got, _ := r.runSessions.Load(id); got != "sess-1" {
		t.Errorf("started with session %v, want sess-1", got)
	}
}

// Deleting or cancelling a task removes its worktrees.
func TestTaskRequest_RemovalCleansWorktrees(t *testing.T) {
	for name, remove := range map[string]func(*Handler, uuid.UUID) *httptest.ResponseRecorder{
		"delete": func(h *Handler, id uuid.UUID) *httptest.ResponseRecorder {
			return serve(idCall(h.DeleteTask, id), http.MethodDelete, "/", "", "")
		},
		"cancel": func(h *Handler, id uuid.UUID) *httptest.ResponseRecorder {
			return serve(idCall(h.UpdateTask, id), http.MethodPatch, "/", `{"status":"cancelled"}`, "")
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newStubRunner()
			h, s, _ := newStubHandler(t, r)
			id := seedTaskIn(t, s, store.TaskStatusWaiting, "")
			if err := s.UpdateTaskWorktrees(t.Context(), id, map[string]string{"/repo": "/wt"}, "task/x"); err != nil {
				t.Fatal(err)
			}
			if rec := remove(h, id); rec.Code/100 != 2 {
				t.Fatalf("status = %d (body %s)", rec.Code, rec.Body)
			}
			if !slices.Equal(r.CleanupWorktreesCalls, []uuid.UUID{id}) {
				t.Errorf("cleaned worktrees of %v, want %s", r.CleanupWorktreesCalls, id)
			}
		})
	}
}

func TestTaskRequest_RestoreWithoutWorkspace(t *testing.T) {
	h := NewHandler(nil, newStubRunner(), t.TempDir(), nil, nil)
	if err := h.applyRestore(context.Background(), uuid.New()); err == nil || err.Error() != "no workspaces configured" {
		t.Errorf("error = %v, want no workspaces configured", err)
	}
}

func TestTaskRequest_EventFiltersAndOutputs(t *testing.T) {
	h, s, b := newStubHandler(t, newStubRunner())
	id := seedTaskIn(t, s, store.TaskStatusBacklog, "")
	for _, typ := range []store.EventType{store.EventTypeSystem, store.EventTypeError} {
		if err := s.InsertEvent(t.Context(), id, typ, map[string]string{"x": "y"}); err != nil {
			t.Fatal(err)
		}
	}
	// Empty entries in the filter are ignored; a filter of only empty entries
	// is no filter.
	for query, want := range map[string]int{"types=,system,": 1, "types=system,error": 2, "types=,": 2, "types=output": 0} {
		rec := serve(idCall(h.GetEvents, id), http.MethodGet, "/?"+query, "", "")
		wantReply(t, rec, http.StatusOK, `"events":[`)
		if got := decodeReply[eventsPageResponse](t, rec); len(got.Events) != want {
			t.Errorf("%s: %d events, want %d", query, len(got.Events), want)
		}
	}

	// Output that was cut on the server is marked, and anything but JSON is
	// served as text.
	outputs := map[string]string{
		"turn-0001.json":       `{"result":"ok"}`,
		"turn-0002.json":       `{"type":"system","subtype":"truncation_notice","truncation_notice":true}`,
		"turn-0001.stderr.txt": "warning",
	}
	for name, content := range outputs {
		if err := b.SaveBlob(id, "outputs/"+name, []byte(content)); err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		h.ServeOutput(rec, httptest.NewRequest(http.MethodGet, "/", nil), id, name)
		wantReply(t, rec, http.StatusOK, content)
		wantType := "application/json"
		if strings.HasSuffix(name, ".txt") {
			wantType = "text/plain; charset=utf-8"
		}
		if got := rec.Header().Get("Content-Type"); got != wantType {
			t.Errorf("%s: content type %q, want %q", name, got, wantType)
		}
		if got := rec.Header().Get("X-Wallfacer-Truncated") == "true"; got != (name == "turn-0002.json") {
			t.Errorf("%s: marked as truncated = %v", name, got)
		}
	}
}
