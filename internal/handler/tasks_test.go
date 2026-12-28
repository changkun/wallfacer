// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/gitutil"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/runner/runnertest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

func TestListTasks_InvalidFailureCategory(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	req := httptest.NewRequest(http.MethodGet, "/api/tasks?failure_category=not-a-category", nil)
	w := httptest.NewRecorder()

	h.ListTasks(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

// TestListTasks_IncludeArchived checks that archived tasks appear when requested.
func TestListTasks_IncludeArchived(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	task, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "archived task"})
	if err != nil {
		t.Fatal(err)
	}
	_ = h.store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusDone)

	_ = h.store.SetTaskArchived(ctx, task.ID, true)

	req := httptest.NewRequest(http.MethodGet, "/api/tasks?include_archived=true", nil)
	w := httptest.NewRecorder()
	h.ListTasks(w, req)

	var tasks []store.Task
	_ = json.UnmarshalRead(w.Body, &tasks, jsonopt.Read)

	if len(tasks) != 1 {
		t.Errorf("expected 1 task (archived included), got %d", len(tasks))
	}
}

// TestCreateTask_RejectsEmptyPrompt verifies that an empty prompt returns 400.
func TestCreateTask_RejectsEmptyPrompt(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	body := `{"prompt": "   "}`
	req := httptest.NewRequest(http.MethodPost, "/api/tasks", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.CreateTask(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

// TestCreateTask_Success verifies that a valid request creates a task.
func TestCreateTask_Success(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	body := `{"prompt": "build a thing"}`
	req := httptest.NewRequest(http.MethodPost, "/api/tasks", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.CreateTask(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
	var task store.Task
	if err := json.UnmarshalRead(w.Body, &task, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if task.Prompt != "build a thing" {
		t.Errorf("expected prompt 'build a thing', got %q", task.Prompt)
	}
	if task.Status != store.TaskStatusBacklog {
		t.Errorf("expected status backlog, got %s", task.Status)
	}
}

// TestUpdateTask_UpdatesPosition verifies that position can be updated.
func TestUpdateTask_UpdatesPosition(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test"})

	body := `{"position": 5}`
	req := httptest.NewRequest(http.MethodPatch, "/api/tasks/"+task.ID.String(), strings.NewReader(body))
	w := httptest.NewRecorder()
	h.UpdateTask(w, req, task.ID)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var updated store.Task
	_ = json.UnmarshalRead(w.Body, &updated, jsonopt.Read)

	if updated.Position != 5 {
		t.Errorf("expected position 5, got %d", updated.Position)
	}
}

// TestDeleteTask_NotFound verifies that deleting a non-existent task returns 404.
func TestDeleteTask_NotFound(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	id := uuid.New()
	req := httptest.NewRequest(http.MethodDelete, "/api/tasks/"+id.String(), nil)
	w := httptest.NewRecorder()
	h.DeleteTask(w, req, id)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404 for non-existent task, got %d", w.Code)
	}
}

// --- GetEvents backward-compatibility and pagination tests ---

// TestGetEvents_Empty verifies that no events returns an empty array.
func TestGetEvents_Empty(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test"})

	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/events", nil)
	w := httptest.NewRecorder()
	h.GetEvents(w, req, task.ID)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var events []store.TaskEvent
	_ = json.UnmarshalRead(w.Body, &events, jsonopt.Read)

	// Events may include the initial state_change from CreateTask in the handler.
	// We just verify the response is valid JSON.
	if events == nil {
		t.Error("expected non-nil events slice")
	}
}

// TestGetEvents_BackwardCompatNoParams verifies that calling without params returns
// a plain JSON array (not a paged envelope), preserving backward compatibility.
func TestGetEvents_BackwardCompatNoParams(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test"})
	_ = h.store.InsertEvent(ctx, task.ID, store.EventTypeOutput, "hello")

	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/events", nil)
	w := httptest.NewRecorder()
	h.GetEvents(w, req, task.ID)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	// Must decode as a plain array, not an object.
	var events []store.TaskEvent
	if err := json.UnmarshalRead(w.Body, &events, jsonopt.Read); err != nil {
		t.Fatalf("expected plain JSON array: %v", err)
	}
	if len(events) == 0 {
		t.Error("expected at least one event")
	}
}

// TestGetEvents_PagedEnvelopeWithLimitParam verifies that providing limit= returns
// the paginated envelope shape.
func TestGetEvents_PagedEnvelopeWithLimitParam(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test"})
	for i := range 5 {
		_ = h.store.InsertEvent(ctx, task.ID, store.EventTypeOutput, i)

	}

	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/events?limit=3", nil)
	w := httptest.NewRecorder()
	h.GetEvents(w, req, task.ID)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var resp eventsPageResponse
	if err := json.UnmarshalRead(w.Body, &resp, jsonopt.Read); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	if len(resp.Events) != 3 {
		t.Errorf("expected 3 events in page, got %d", len(resp.Events))
	}
	if !resp.HasMore {
		t.Error("expected HasMore=true")
	}
}

// TestGetEvents_PagedAfterCursor verifies that the after= cursor excludes earlier events.
func TestGetEvents_PagedAfterCursor(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test"})
	for i := range 5 {
		_ = h.store.InsertEvent(ctx, task.ID, store.EventTypeOutput, i)

	}

	// Get first page.
	req1 := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/events?limit=3", nil)
	w1 := httptest.NewRecorder()
	h.GetEvents(w1, req1, task.ID)

	var page1 eventsPageResponse
	_ = json.UnmarshalRead(w1.Body, &page1, jsonopt.Read)

	// Use cursor from page1 to get page2.
	url2 := fmt.Sprintf("/api/tasks/%s/events?after=%d&limit=10", task.ID.String(), page1.NextAfter)
	req2 := httptest.NewRequest(http.MethodGet, url2, nil)
	w2 := httptest.NewRecorder()
	h.GetEvents(w2, req2, task.ID)

	if w2.Code != http.StatusOK {
		t.Fatalf("expected 200 for page2, got %d", w2.Code)
	}
	var page2 eventsPageResponse
	_ = json.UnmarshalRead(w2.Body, &page2, jsonopt.Read)

	// All events in page2 must have IDs strictly greater than the cursor.
	for _, ev := range page2.Events {
		if ev.ID <= page1.NextAfter {
			t.Errorf("event ID %d should be > cursor %d", ev.ID, page1.NextAfter)
		}
	}
	if page2.HasMore {
		t.Error("expected HasMore=false for last page")
	}
}

// TestGetEvents_LimitCappedAt1000 verifies that limit > 1000 is accepted but capped.
func TestGetEvents_LimitCappedAt1000(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test"})
	for i := range 3 {
		_ = h.store.InsertEvent(ctx, task.ID, store.EventTypeOutput, i)

	}

	req := httptest.NewRequest(http.MethodGet,
		"/api/tasks/"+task.ID.String()+"/events?limit=9999", nil)
	w := httptest.NewRecorder()
	h.GetEvents(w, req, task.ID)

	// Should succeed (limit is silently capped, not rejected).
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var resp eventsPageResponse
	_ = json.UnmarshalRead(w.Body, &resp, jsonopt.Read)

	if len(resp.Events) == 0 {
		t.Error("expected some events")
	}
}

// TestGetEvents_AllValidTypes verifies that all known event types are accepted.
func TestGetEvents_AllValidTypes(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test"})

	allTypes := "state_change,output,error,system,feedback,span_start,span_end"
	req := httptest.NewRequest(http.MethodGet,
		"/api/tasks/"+task.ID.String()+"/events?types="+allTypes, nil)
	w := httptest.NewRecorder()
	h.GetEvents(w, req, task.ID)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for all valid types, got %d: %s", w.Code, w.Body.String())
	}
}

// TestGetEvents_ChangesOfThePrompt asks for each of the two kinds that a chat
// about the prompt of a task leaves, and gets that one.
func TestGetEvents_ChangesOfThePrompt(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	task, err := h.store.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "test"})
	if err != nil {
		t.Fatal(err)
	}
	kinds := []store.EventType{store.EventTypePromptRound, store.EventTypePromptRoundRevert}
	for _, kind := range kinds {
		if err := h.store.InsertEvent(t.Context(), task.ID, kind, map[string]string{}); err != nil {
			t.Fatal(err)
		}
	}
	for _, kind := range kinds {
		w := httptest.NewRecorder()
		h.GetEvents(w, httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/events?types="+string(kind), nil), task.ID)
		var got eventsPageResponse
		if err := json.Unmarshal(w.Body.Bytes(), &got, jsonopt.Read); err != nil || len(got.Events) != 1 || got.Events[0].EventType != kind {
			t.Errorf("types=%s: %d %s, want the one event of that kind", kind, w.Code, w.Body)
		}
	}
}

// TestGetEvents_TotalFilteredAccountsForTypeFilter verifies TotalFiltered counts
// only type-matching events, not all events.
func TestGetEvents_TotalFilteredAccountsForTypeFilter(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test"})
	for i := range 6 {
		_ = h.store.InsertEvent(ctx, task.ID, store.EventTypeOutput, i)

	}
	_ = h.store.InsertEvent(ctx, task.ID, store.EventTypeError, "e")

	req := httptest.NewRequest(http.MethodGet,
		"/api/tasks/"+task.ID.String()+"/events?types=output&limit=2", nil)
	w := httptest.NewRecorder()
	h.GetEvents(w, req, task.ID)

	var resp eventsPageResponse
	_ = json.UnmarshalRead(w.Body, &resp, jsonopt.Read)

	if len(resp.Events) != 2 {
		t.Errorf("expected 2 events in page, got %d", len(resp.Events))
	}
	if resp.TotalFiltered != 6 {
		t.Errorf("TotalFiltered = %d, want 6 (output-only count)", resp.TotalFiltered)
	}
	if !resp.HasMore {
		t.Error("expected HasMore=true (6 output events, limit=2)")
	}
}

// TestServeOutput_JSONFile verifies that a JSON file is served with the correct content type.
func TestServeOutput_JSONFile(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test"})

	// Manually create the outputs directory and a turn file.
	outputsDir := filepath.Join(h.store.DataDir(), task.ID.String(), "outputs")
	if err := os.MkdirAll(outputsDir, 0755); err != nil {
		t.Fatal(err)
	}
	filePath := filepath.Join(outputsDir, "turn-0001.json")
	if err := os.WriteFile(filePath, []byte(`{"turn": 1}`), 0644); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/outputs/turn-0001.json", nil)
	w := httptest.NewRecorder()
	h.ServeOutput(w, req, task.ID, "turn-0001.json")

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	ct := w.Header().Get("Content-Type")
	if !strings.Contains(ct, "application/json") {
		t.Errorf("expected application/json content-type, got %q", ct)
	}
}

// TestGenerateMissingTitles_NoUntitled verifies response when all tasks have titles.
func TestGenerateMissingTitles_NoUntitled(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test"})
	_ = h.store.UpdateTaskTitle(ctx, task.ID, "My Task Title")

	req := httptest.NewRequest(http.MethodPost, "/api/tasks/generate-titles", nil)
	w := httptest.NewRecorder()
	h.GenerateMissingTitles(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var resp map[string]any
	_ = json.UnmarshalRead(w.Body, &resp, jsonopt.Read)

	if queued, ok := resp["queued"].(float64); !ok || queued != 0 {
		t.Errorf("expected queued=0, got %v", resp["queued"])
	}
}

// TestGenerateMissingTitles_LimitParam verifies the limit query parameter is respected.
func TestGenerateMissingTitles_LimitParam(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	for range 5 {
		_, _ = h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "task without title"})

	}

	req := httptest.NewRequest(http.MethodPost, "/api/tasks/generate-titles?limit=2", nil)
	w := httptest.NewRecorder()
	h.GenerateMissingTitles(w, req)

	var resp map[string]any
	_ = json.UnmarshalRead(w.Body, &resp, jsonopt.Read)

	if queued, ok := resp["queued"].(float64); !ok || queued != 2 {
		t.Errorf("expected queued=2, got %v", resp["queued"])
	}
	if total, ok := resp["total_without_title"].(float64); !ok || total != 5 {
		t.Errorf("expected total_without_title=5, got %v", resp["total_without_title"])
	}
}

// --- PATCH depends_on tests ---

// TestUpdateTask_SetDependsOn_Valid verifies setting a single valid dependency.
func TestUpdateTask_SetDependsOn_Valid(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	a, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "dep"})
	b, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "task"})

	body := `{"depends_on": ["` + a.ID.String() + `"]}`
	req := httptest.NewRequest(http.MethodPatch, "/api/tasks/"+b.ID.String(), strings.NewReader(body))
	w := httptest.NewRecorder()
	h.UpdateTask(w, req, b.ID)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var updated store.Task
	_ = json.UnmarshalRead(w.Body, &updated, jsonopt.Read)

	if len(updated.DependsOn) != 1 || updated.DependsOn[0] != a.ID.String() {
		t.Errorf("expected DependsOn=[%s], got %v", a.ID, updated.DependsOn)
	}
}

// TestUpdateTask_SetDependsOn_ClearsWithEmpty verifies that sending depends_on: []
// removes all dependencies.
func TestUpdateTask_SetDependsOn_ClearsWithEmpty(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	a, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "dep"})
	b, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "task"})
	_ = h.store.UpdateTaskDependsOn(ctx, b.ID, []string{a.ID.String()})

	body := `{"depends_on": []}`
	req := httptest.NewRequest(http.MethodPatch, "/api/tasks/"+b.ID.String(), strings.NewReader(body))
	w := httptest.NewRecorder()
	h.UpdateTask(w, req, b.ID)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var updated store.Task
	_ = json.UnmarshalRead(w.Body, &updated, jsonopt.Read)

	if len(updated.DependsOn) != 0 {
		t.Errorf("expected DependsOn nil/empty after clear, got %v", updated.DependsOn)
	}
}

// TestUpdateTask_SetDependsOn_Cycle makes tasks that each depend on the next,
// and refuses that the last one depends on the first.
func TestUpdateTask_SetDependsOn_Cycle(t *testing.T) {
	t.Parallel()
	for name, length := range map[string]int{"on itself": 1, "direct": 2, "transitive": 3} {
		t.Run(name, func(t *testing.T) {
			h := newTestHandler(t)
			ctx := t.Context()
			var ids []uuid.UUID
			for i := range length {
				task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "task"})
				ids = append(ids, task.ID)
				if i > 0 {
					_ = h.store.UpdateTaskDependsOn(ctx, ids[i-1], []string{task.ID.String()})
				}
			}
			body := `{"depends_on": ["` + ids[0].String() + `"]}`
			req := httptest.NewRequest(http.MethodPatch, "/", strings.NewReader(body))
			w := httptest.NewRecorder()
			h.UpdateTask(w, req, ids[length-1])
			wantResponse(t, w, http.StatusUnprocessableEntity, "task_dependency_cycle")
		})
	}
}

// TestUpdateTask_SetDependsOn_AbsentFieldNoOp verifies that omitting depends_on in
// the PATCH body does not clear existing dependencies.
func TestUpdateTask_SetDependsOn_AbsentFieldNoOp(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	a, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "dep"})
	b, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "task"})
	_ = h.store.UpdateTaskDependsOn(ctx, b.ID, []string{a.ID.String()})

	// PATCH with position only — no depends_on key.
	body := `{"position": 5}`
	req := httptest.NewRequest(http.MethodPatch, "/api/tasks/"+b.ID.String(), strings.NewReader(body))
	w := httptest.NewRecorder()
	h.UpdateTask(w, req, b.ID)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var updated store.Task
	_ = json.UnmarshalRead(w.Body, &updated, jsonopt.Read)

	if len(updated.DependsOn) != 1 || updated.DependsOn[0] != a.ID.String() {
		t.Errorf("expected DependsOn unchanged, got %v", updated.DependsOn)
	}
}

// --- Auto-promoter dependency tests ---

// TestTryAutoPromote_SkipsBlockedTask verifies that the auto-promoter skips the
// lowest-position backlog task when its dependencies are not satisfied, and
// promotes the next eligible task instead.
func TestTryAutoPromote_SkipsBlockedTask(t *testing.T) {
	t.Parallel()
	h, envPath := newTestHandlerWithEnv(t)
	// The runner caps default parallel to 1; opt into more slots so the
	// promoter has room beyond the already-in-progress dep task.
	limit := "5"
	if err := envconfig.Update(envPath, envconfig.Updates{MaxParallel: &limit}); err != nil {
		t.Fatalf("envconfig.Update: %v", err)
	}
	h.runner = &runnertest.MockRunner{}
	h.cachedMaxParallel.Invalidate()
	h.autoimplement.Store(true)

	ctx := context.Background()
	// dep: already in_progress (simulating it was started earlier), so it is
	// not a backlog candidate. blocked's dependency on dep is unsatisfied because
	// dep is in_progress, not done.
	dep, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "dep"})
	_ = h.store.UpdateTaskStatus(ctx, dep.ID, store.TaskStatusInProgress)

	// blocked: lowest position (0), but depends on dep (in_progress, not done).
	blocked, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "blocked"})
	_ = h.store.UpdateTaskDependsOn(ctx, blocked.ID, []string{dep.ID.String()})

	_ = h.store.UpdateTaskPosition(ctx, blocked.ID, 0)

	// eligible: higher position (1), no dependencies.
	eligible, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "eligible"})
	_ = h.store.UpdateTaskPosition(ctx, eligible.ID, 1)

	h.tryAutoPromote(ctx)

	tasks := h.store.ListTasks(ctx, false)
	statusOf := func(id interface{ String() string }) store.TaskStatus {
		for _, t := range tasks {
			if t.ID.String() == id.String() {
				return t.Status
			}
		}
		return store.TaskStatus("unknown")
	}

	if statusOf(blocked.ID) != store.TaskStatusBacklog {
		t.Errorf("expected blocked task to remain backlog, got %s", statusOf(blocked.ID))
	}
	// dep and eligible may or may not be promoted depending on position; verify eligible was promoted.
	eligibleStatus := statusOf(eligible.ID)
	if !hasStarted(eligibleStatus) {
		t.Errorf("expected eligible task to be in_progress, got %s", eligibleStatus)
	}
}

// hasStarted reports whether a task left the backlog. No agent is installed for
// these tests, so a task that started can have failed already.
func hasStarted(status store.TaskStatus) bool {
	return status == store.TaskStatusInProgress || status == store.TaskStatusFailed
}

// TestTryAutoPromote_DoesNotCountTestRuns verifies that test-run in_progress
// tasks (IsTestRun=true) do not count against the regular task concurrency limit,
// so testing tasks cannot starve regular backlog promotions.
func TestTryAutoPromote_DoesNotCountTestRuns(t *testing.T) {
	t.Parallel()
	h, envPath := newTestHandlerWithEnv(t)
	h.autoimplement.Store(true)
	ctx := context.Background()

	// Set regular max to 1.
	if err := os.WriteFile(envPath, []byte("WALLFACER_MAX_PARALLEL=1\n"), 0644); err != nil {
		t.Fatal(err)
	}

	// One test-run in_progress task (should not occupy the regular slot).
	testTask, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test run"})
	_ = h.store.ForceUpdateTaskStatus(ctx, testTask.ID, store.TaskStatusInProgress)

	_ = h.store.UpdateTaskTestRun(ctx, testTask.ID, true, "")

	// One backlog task that should be promoted.
	backlog, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "backlog task"})

	h.tryAutoPromote(ctx)

	got, _ := h.store.GetTask(ctx, backlog.ID)
	if !hasStarted(got.Status) {
		t.Errorf("expected backlog task to be promoted (test-run should not block regular slots), got %s", got.Status)
	}
}

// --- checkAndSyncWaitingTasks tests ---

// TestCheckAndSyncWaitingTasks_SkipsNonWaiting verifies that tasks not in the
// waiting state are left untouched.
func TestCheckAndSyncWaitingTasks_SkipsNonWaiting(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	h.SetAutosync(true)
	ctx := context.Background()

	repo := setupRepo(t)
	wt := filepath.Join(t.TempDir(), "wt")
	gitRun(t, repo, "worktree", "add", "-b", "task-branch", wt, "HEAD")

	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test"})
	// Leave the task in backlog (not waiting).
	_ = h.store.UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: wt}, "task-branch")

	// Add a commit to main so the worktree would be behind — but task isn't waiting.
	_ = os.WriteFile(filepath.Join(repo, "new.txt"), []byte("upstream\n"), 0644)

	gitRun(t, repo, "add", ".")
	gitRun(t, repo, "commit", "-m", "upstream commit")

	h.checkAndSyncWaitingTasks(ctx)

	got, _ := h.store.GetTask(ctx, task.ID)
	if got.Status != store.TaskStatusBacklog {
		t.Errorf("expected task to remain in backlog, got %s", got.Status)
	}
}

// TestCheckAndSyncWaitingTasks_SyncsAtFullCapacity verifies that sync proceeds
// even when regular task capacity is fully saturated. Sync operations are
// lightweight git rebases and do not take the place of an agent.
func TestCheckAndSyncWaitingTasks_SyncsAtFullCapacity(t *testing.T) {
	t.Parallel()
	h, envPath := newTestHandlerWithEnv(t)
	h.SetAutosync(true)
	ctx := context.Background()

	if err := os.WriteFile(envPath, []byte("WALLFACER_MAX_PARALLEL=1\n"), 0644); err != nil {
		t.Fatal(err)
	}

	// Fill all regular capacity.
	regular, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "regular task"})
	_ = h.store.ForceUpdateTaskStatus(ctx, regular.ID, store.TaskStatusInProgress)

	repo := setupRepo(t)

	// Create a bare clone to serve as "origin" so that FetchOrigin succeeds.
	// Without a remote, FetchOrigin fails and the stale-fetch guard skips the
	// task, so the sync check never runs.
	bare := filepath.Join(t.TempDir(), "bare.git")
	if out, err := exec.Command("git", "clone", "--bare", repo, bare).CombinedOutput(); err != nil {
		t.Fatalf("git clone --bare: %v\n%s", err, out)
	}
	gitRun(t, repo, "remote", "add", "origin", bare)

	wt := filepath.Join(t.TempDir(), "wt")
	gitRun(t, repo, "worktree", "add", "-b", "task-branch", wt, "HEAD")

	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test task"})
	_ = h.store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusWaiting)

	_ = h.store.UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: wt}, "task-branch")

	if err := os.WriteFile(filepath.Join(repo, "upstream.txt"), []byte("upstream\n"), 0644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, repo, "add", ".")
	gitRun(t, repo, "commit", "-m", "upstream commit")
	// Push the new commit to origin so FetchOrigin has something to fetch.
	gitRun(t, repo, "push", "origin", "main")

	h.checkAndSyncWaitingTasks(ctx)
	settle(t, h.runner)

	got, _ := h.store.GetTask(ctx, task.ID)
	if got.Status != store.TaskStatusWaiting {
		t.Fatalf("expected task to return to waiting after auto-sync, got %s", got.Status)
	}

	behind, err := gitutil.CommitsBehind(repo, wt)
	if err != nil {
		t.Fatalf("CommitsBehind: %v", err)
	}
	if behind != 0 {
		t.Fatalf("expected synced worktree to be up to date, got behind=%d", behind)
	}
}

// TestCheckAndSyncWaitingTasks_DisabledNoOp verifies that auto-sync does nothing
// when the autosync toggle is off.
func TestCheckAndSyncWaitingTasks_DisabledNoOp(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	// autosync is off by default
	ctx := context.Background()

	repo := setupRepo(t)
	wt := filepath.Join(t.TempDir(), "wt")
	gitRun(t, repo, "worktree", "add", "-b", "task-branch", wt, "HEAD")

	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test"})
	_ = h.store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusWaiting)

	_ = h.store.UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: wt}, "task-branch")

	// Add a commit to main so the worktree is behind.
	_ = os.WriteFile(filepath.Join(repo, "upstream.txt"), []byte("upstream\n"), 0644)

	gitRun(t, repo, "add", ".")
	gitRun(t, repo, "commit", "-m", "upstream commit")

	h.checkAndSyncWaitingTasks(ctx)

	got, _ := h.store.GetTask(ctx, task.ID)
	if got.Status != store.TaskStatusWaiting {
		t.Errorf("expected task to remain waiting when autosync is off, got %s", got.Status)
	}
}

// --- tryAutoTest tests ---

// waitingInWorktree makes a task that waits, with a worktree that is up to date.
func waitingInWorktree(t *testing.T, h *Board) *store.Task {
	t.Helper()
	ctx := t.Context()
	repo := setupRepo(t)
	wt := filepath.Join(t.TempDir(), "wt")
	gitRun(t, repo, "worktree", "add", "-b", "task-branch", wt, "HEAD")
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test task"})
	_ = h.store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusWaiting)
	_ = h.store.UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: wt}, "task-branch")
	got, _ := h.store.GetTask(ctx, task.ID)
	return got
}

// removeWorktrees deletes the folders in which the task works.
func removeWorktrees(t *testing.T, task *store.Task) {
	t.Helper()
	for _, wt := range task.WorktreePaths {
		if err := os.RemoveAll(wt); err != nil {
			t.Fatal(err)
		}
	}
}

// TestTryAutoTest_LeavesTaskAlone changes one thing about a task that would be
// tested, and expects no test.
func TestTryAutoTest_LeavesTaskAlone(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(*testing.T, *Board, *store.Task){
		"switched off by default": nil,
		"not waiting": func(t *testing.T, h *Board, task *store.Task) {
			_ = h.store.ForceUpdateTaskStatus(t.Context(), task.ID, store.TaskStatusBacklog)
		},
		"tested before": func(t *testing.T, h *Board, task *store.Task) {
			_ = h.store.UpdateTaskTestRun(t.Context(), task.ID, false, "pass")
		},
		"being tested": func(t *testing.T, h *Board, task *store.Task) {
			_ = h.store.UpdateTaskTestRun(t.Context(), task.ID, true, "")
		},
		"worktree is gone": func(t *testing.T, _ *Board, task *store.Task) { removeWorktrees(t, task) },
	} {
		t.Run(name, func(t *testing.T) {
			h := newTestHandler(t)
			task := waitingInWorktree(t, h)
			if change != nil {
				h.SetAutotest(true)
				change(t, h, task)
			}
			before, _ := h.store.GetTask(t.Context(), task.ID)
			h.tryAutoTest(t.Context())
			if got, _ := h.store.GetTask(t.Context(), task.ID); got.Status != before.Status || got.IsTestRun != before.IsTestRun {
				t.Errorf("status = %s, test run = %v, want %s and %v as before", got.Status, got.IsTestRun, before.Status, before.IsTestRun)
			}
		})
	}
}

// TestTryAutoTest_RespectsMaxTestConcurrencyLimit verifies that tryAutoTest does
// not trigger more test runs than the configured WALLFACER_MAX_TEST_PARALLEL limit.
func TestTryAutoTest_RespectsMaxTestConcurrencyLimit(t *testing.T) {
	t.Parallel()
	h, envPath := newTestHandlerWithEnv(t)
	h.SetAutotest(true)
	ctx := context.Background()

	// Set test-run max parallel to 1 via the dedicated variable.
	if err := os.WriteFile(envPath, []byte("WALLFACER_MAX_TEST_PARALLEL=1\n"), 0644); err != nil {
		t.Fatal(err)
	}

	// Create a repo with two worktrees (one per task).
	repo := setupRepo(t)
	wt1 := filepath.Join(t.TempDir(), "wt1")
	wt2 := filepath.Join(t.TempDir(), "wt2")
	gitRun(t, repo, "worktree", "add", "-b", "branch-1", wt1, "HEAD")
	gitRun(t, repo, "worktree", "add", "-b", "branch-2", wt2, "HEAD")

	// Two waiting tasks, both eligible for auto-test.
	task1, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "task 1"})
	_ = h.store.ForceUpdateTaskStatus(ctx, task1.ID, store.TaskStatusWaiting)

	_ = h.store.UpdateTaskWorktrees(ctx, task1.ID, map[string]string{repo: wt1}, "branch-1")

	task2, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "task 2"})
	_ = h.store.ForceUpdateTaskStatus(ctx, task2.ID, store.TaskStatusWaiting)

	_ = h.store.UpdateTaskWorktrees(ctx, task2.ID, map[string]string{repo: wt2}, "branch-2")

	h.tryAutoTest(ctx)

	// With test max=1 and no prior test-run in-progress tasks, exactly one test run should start.
	tasks := h.store.ListTasks(ctx, false)
	testInProgress := 0
	for _, task := range tasks {
		if task.Status == store.TaskStatusInProgress && task.IsTestRun {
			testInProgress++
		}
	}
	if testInProgress != 1 {
		t.Errorf("expected exactly 1 test run to start (max=1), got %d test in_progress", testInProgress)
	}
}

// TestTryAutoTest_RegularTasksDoNotConsumeTestSlots verifies that regular
// in_progress tasks (IsTestRun=false) do not count against the test concurrency
// limit, so a full backlog of regular work cannot starve auto-test.
func TestTryAutoTest_RegularTasksDoNotConsumeTestSlots(t *testing.T) {
	t.Parallel()
	h, envPath := newTestHandlerWithEnv(t)
	h.SetAutotest(true)
	ctx := context.Background()

	// Set test-run max parallel to 1 and regular max to 2.
	if err := os.WriteFile(envPath, []byte("WALLFACER_MAX_PARALLEL=2\nWALLFACER_MAX_TEST_PARALLEL=1\n"), 0644); err != nil {
		t.Fatal(err)
	}

	// Two regular tasks already in_progress (fills the regular slots).
	for i := range 2 {
		reg, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: fmt.Sprintf("regular %d", i)})
		_ = h.store.ForceUpdateTaskStatus(ctx, reg.ID, store.TaskStatusInProgress)

	}

	// One waiting task eligible for auto-test.
	repo := setupRepo(t)
	wt := filepath.Join(t.TempDir(), "wt")
	gitRun(t, repo, "worktree", "add", "-b", "task-branch", wt, "HEAD")

	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test task"})
	_ = h.store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusWaiting)

	_ = h.store.UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: wt}, "task-branch")

	h.tryAutoTest(ctx)

	// The test run must have started despite both regular slots being full.
	got, _ := h.store.GetTask(ctx, task.ID)
	if got.Status != store.TaskStatusInProgress {
		t.Errorf("expected test task to be promoted to in_progress (regular slots full should not block tests), got %s", got.Status)
	}
	if !got.IsTestRun {
		t.Error("expected IsTestRun to be set on auto-tested task")
	}
}

func TestTryAutoPromote_ResumesFailedTestFeedbackWhenAutoimplementEnabled(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("requires Unix shell")
	}
	s, err := storetest.NewFileStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	cmdPath := filepath.Join(t.TempDir(), "fake-runner.sh")
	script := "#!/bin/sh\nsleep 0.2\nprintf '%s\\n' '{\"result\":\"need more work\",\"session_id\":\"impl-sess\",\"stop_reason\":\"\",\"is_error\":false,\"total_cost_usd\":0.001}'\n"
	if err := os.WriteFile(cmdPath, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}

	repo := setupRepo(t)
	wt := filepath.Join(t.TempDir(), "wt")
	gitRun(t, repo, "worktree", "add", "-b", "task-branch", wt, "HEAD")

	r := runner.NewRunner(s, runner.RunnerConfig{
		WorktreesDir: t.TempDir(),
		Workspaces:   []string{repo},
		Binaries:     harness.Binaries{harness.Claude: cmdPath, harness.Codex: cmdPath},
	})
	t.Cleanup(r.Shutdown)

	h := newHandler(t, s, r, t.TempDir(), []string{repo}, nil)
	// Only one task is promoted here and nothing else occupies a slot, so the
	// default cap of 1 is enough — no parallelism override needed.
	h.SetAutoimplement(true)
	ctx := context.Background()

	task, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "failed test follow-up"})
	if err != nil {
		t.Fatal(err)
	}
	_ = h.store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusWaiting)

	_ = h.store.UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: wt}, "task-branch")

	_ = h.store.UpdateTaskResult(ctx, task.ID, "implementation result", "impl-sess", "", 2)

	if err := h.store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	if _, err := h.store.EndTest(ctx, task.ID, "fail", "Automated test verification failed.\n\n- fix the broken assertion"); err != nil {
		t.Fatal(err)
	}

	h.tryAutoPromote(ctx)

	got, err := h.store.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status == store.TaskStatusWaiting {
		t.Fatalf("expected task to resume to in_progress, got %s", got.Status)
	}
	if got.LastTestResult != "" {
		t.Fatalf("expected last_test_result to be cleared on resume, got %q", got.LastTestResult)
	}

	settle(t, r) // the agent has been told by then
	events, err := h.store.GetEvents(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	foundFeedback := false
	for _, event := range events {
		if event.EventType == store.EventTypeMessage && strings.Contains(string(event.Data), "fix the broken assertion") {
			foundFeedback = true
		}
	}
	if !foundFeedback {
		t.Fatal("expected failed test outcome to be told to the agent")
	}
}

// --- tryAutoSubmit tests ---

// TestTryAutoSubmit_LeavesTaskAlone changes one thing about a task that would be
// submitted, and expects it to stay where it is.
func TestTryAutoSubmit_LeavesTaskAlone(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(*testing.T, *Board, *store.Task){
		"switched off by default": nil,
		"not waiting": func(t *testing.T, h *Board, task *store.Task) {
			_ = h.store.ForceUpdateTaskStatus(t.Context(), task.ID, store.TaskStatusBacklog)
		},
		"not tested": func(t *testing.T, h *Board, task *store.Task) {
			_ = h.store.UpdateTaskTestRun(t.Context(), task.ID, false, "")
		},
		"failed its test": func(t *testing.T, h *Board, task *store.Task) {
			_ = h.store.UpdateTaskTestRun(t.Context(), task.ID, false, "fail")
		},
		"being tested": func(t *testing.T, h *Board, task *store.Task) {
			_ = h.store.UpdateTaskTestRun(t.Context(), task.ID, true, "pass")
		},
		"worktree is gone": func(t *testing.T, _ *Board, task *store.Task) { removeWorktrees(t, task) },
	} {
		t.Run(name, func(t *testing.T) {
			h := newTestHandler(t)
			task := waitingInWorktree(t, h)
			_ = h.store.UpdateTaskTestRun(t.Context(), task.ID, false, "pass")
			if change != nil {
				h.SetAutosubmit(true)
				change(t, h, task)
			}
			before, _ := h.store.GetTask(t.Context(), task.ID)
			h.tryAutoSubmit(t.Context())
			if got, _ := h.store.GetTask(t.Context(), task.ID); got.Status != before.Status {
				t.Errorf("status = %s, want %s as before", got.Status, before.Status)
			}
		})
	}
}

func TestTryAutoSubmit_ProcessesOnlyWaitingTasks(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	h.SetAutosubmit(true)
	ctx := context.Background()

	repo := setupRepo(t)
	waitingWT := filepath.Join(t.TempDir(), "waiting-wt")
	gitRun(t, repo, "worktree", "add", "-b", "waiting-branch", waitingWT, "HEAD")

	doneWT := filepath.Join(t.TempDir(), "done-wt")
	gitRun(t, repo, "worktree", "add", "-b", "done-branch", doneWT, "HEAD")

	waitingTask, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "verified waiting task"})
	_ = h.store.ForceUpdateTaskStatus(ctx, waitingTask.ID, store.TaskStatusWaiting)

	_ = h.store.UpdateTaskWorktrees(ctx, waitingTask.ID, map[string]string{repo: waitingWT}, "waiting-branch")

	_ = h.store.UpdateTaskTestRun(ctx, waitingTask.ID, false, "pass")

	doneTask, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "verified done task"})
	_ = h.store.ForceUpdateTaskStatus(ctx, doneTask.ID, store.TaskStatusDone)

	_ = h.store.UpdateTaskWorktrees(ctx, doneTask.ID, map[string]string{repo: doneWT}, "done-branch")

	_ = h.store.UpdateTaskTestRun(ctx, doneTask.ID, false, "pass")

	h.tryAutoSubmit(ctx)
	waitLanded(t, h.store, waitingTask.ID)

	gotDone, _ := h.store.GetTask(ctx, doneTask.ID)
	if gotDone.Status != store.TaskStatusDone {
		t.Fatalf("expected done task to remain done, got %s", gotDone.Status)
	}

	events, err := h.store.GetEvents(ctx, doneTask.ID)
	if err != nil {
		t.Fatalf("GetEvents(done task): %v", err)
	}
	for _, event := range events {
		if event.EventType != store.EventTypeStateChange {
			continue
		}
		var data map[string]string
		if err := json.Unmarshal(event.Data, &data, jsonopt.Read); err != nil {
			t.Fatalf("json.Unmarshal(event data): %v", err)
		}
		if data["trigger"] == string(store.TriggerAutoSubmit) {
			t.Fatalf("done task should not receive auto-submit state changes: %#v", event.Data)
		}
	}
}

// TestTryAutoSubmit_SkipsBehindTip verifies that tasks whose worktrees are behind the
// default branch are not auto-submitted.
func TestTryAutoSubmit_SkipsBehindTip(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	h.SetAutosubmit(true)
	ctx := context.Background()

	repo := setupRepo(t)
	// Add a bare remote so the behind-tip check is not skipped for local-only repos.
	origin := t.TempDir()
	gitRun(t, origin, "init", "--bare")
	gitRun(t, repo, "remote", "add", "origin", origin)
	gitRun(t, repo, "push", "-u", "origin", "main")

	wt := filepath.Join(t.TempDir(), "wt")
	gitRun(t, repo, "worktree", "add", "-b", "task-branch", wt, "HEAD")

	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "verified task"})
	_ = h.store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusWaiting)

	_ = h.store.UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: wt}, "task-branch")

	_ = h.store.UpdateTaskTestRun(ctx, task.ID, false, "pass")

	// Add a commit to main so the worktree is behind by 1.
	_ = os.WriteFile(filepath.Join(repo, "upstream.txt"), []byte("upstream\n"), 0644)

	gitRun(t, repo, "add", ".")
	gitRun(t, repo, "commit", "-m", "upstream commit")

	h.tryAutoSubmit(ctx)

	got, _ := h.store.GetTask(ctx, task.ID)
	if got.Status != store.TaskStatusWaiting {
		t.Errorf("expected behind-tip task to remain waiting, got %s", got.Status)
	}
}

// TestTryAutoSubmit_SubmitsEligibleTaskNoSession verifies that a verified, up-to-date,
// conflict-free waiting task with no session lands and is done, and that a
// summary.json is written so the task appears in cost dashboards.
func TestTryAutoSubmit_SubmitsEligibleTaskNoSession(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	h.SetAutosubmit(true)
	ctx := context.Background()

	repo := setupRepo(t)
	wt := filepath.Join(t.TempDir(), "wt")
	gitRun(t, repo, "worktree", "add", "-b", "task-branch", wt, "HEAD")

	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "verified task"})
	_ = h.store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusWaiting)

	_ = h.store.UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: wt}, "task-branch")

	_ = h.store.UpdateTaskTestRun(ctx, task.ID, false, "pass")

	h.tryAutoSubmit(ctx)
	waitLanded(t, h.store, task.ID)

	// summary.json must be present so the task shows up in ListSummaries / cost dashboards.
	summary, err := h.store.LoadSummary(task.ID)
	if err != nil {
		t.Fatalf("LoadSummary: %v", err)
	}
	if summary == nil {
		t.Error("summary.json not written for no-session auto-submitted task")
	}
}

// TestTryAutoSubmit_CommitMessageFailureReturnsToWaiting verifies that when
// auto-submit's commit fails at message generation, the task returns to waiting
// for review with no placeholder commit merged. The board toggles stay enabled
// (the recovery opens only the transient auto-submit circuit breaker).
func TestTryAutoSubmit_CommitMessageFailureReturnsToWaiting(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	// No agent is installed here, so the commit message cannot be written.
	h.SetAutoimplement(true)
	h.SetAutotest(true)
	h.SetAutosubmit(true)
	ctx := context.Background()

	repo := setupRepo(t)
	wt := filepath.Join(t.TempDir(), "wt-autosubmit-fail")
	gitRun(t, repo, "worktree", "add", "-b", "task-autosubmit-fail", wt, "HEAD")
	if err := os.WriteFile(filepath.Join(wt, "feature.txt"), []byte("new work\n"), 0644); err != nil {
		t.Fatal(err)
	}

	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "verified task"})
	_ = h.store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusWaiting)

	_ = h.store.UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: wt}, "task-autosubmit-fail")

	_ = h.store.UpdateTaskTestRun(ctx, task.ID, false, "pass")

	setTaskSessionID(t, h, task.ID, "sess-autosubmit-fail")

	h.tryAutoSubmit(ctx)

	waitReturned(t, h.store, task.ID)

	got, _ := h.store.GetTask(ctx, task.ID)
	if got == nil || got.Status != store.TaskStatusWaiting {
		t.Fatalf("expected task to return to waiting, got %v", got.Status)
	}
	if got := gitRun(t, repo, "rev-list", "--count", "HEAD"); got != "1" {
		t.Fatalf("expected no placeholder commit to land, got %s commits", got)
	}
	if !h.AutoimplementEnabled() || !h.AutotestEnabled() || !h.AutosubmitEnabled() {
		t.Fatal("expected board toggles to remain enabled (only the circuit breaker opens)")
	}
}

// --- Trigger attribution tests ---

// TestSubmitFeedback_EventHasFeedbackTrigger verifies that the state_change
// event emitted by SubmitFeedback contains "trigger": "feedback".
func TestSubmitFeedback_EventHasFeedbackTrigger(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test"})
	_ = h.store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusWaiting)

	body := `{"message": "please continue"}`
	req := httptest.NewRequest(http.MethodPost, "/api/tasks/"+task.ID.String()+"/feedback", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.SubmitFeedback(w, req, task.ID)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	// Find the state_change event that records waiting → in_progress.
	events, err := h.store.GetEvents(ctx, task.ID)
	if err != nil {
		t.Fatalf("GetEvents: %v", err)
	}
	var found bool
	for _, ev := range events {
		if ev.EventType != store.EventTypeStateChange {
			continue
		}
		var data map[string]string
		if err := json.Unmarshal(ev.Data, &data, jsonopt.Read); err != nil {
			continue
		}
		if data["from"] == string(store.TaskStatusWaiting) && data["to"] == string(store.TaskStatusInProgress) {
			found = true
			if data["trigger"] != string(store.TriggerFeedback) {
				t.Errorf("expected trigger=%q, got %q", store.TriggerFeedback, data["trigger"])
			}
		}
	}
	if !found {
		t.Error("expected a state_change event from waiting → in_progress, none found")
	}
}

// --- strict JSON decoding ---

// TestCreateTask_RejectsTrailingContent verifies that trailing data after the
// JSON object returns 400.
func TestCreateTask_RejectsTrailingContent(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	body := `{"prompt": "build a thing"} extra garbage`
	req := httptest.NewRequest(http.MethodPost, "/api/tasks", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.CreateTask(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for trailing content, got %d: %s", w.Code, w.Body.String())
	}
}

// ---------------------------------------------------------------------------
// BatchCreateTasks tests
// ---------------------------------------------------------------------------

// batchBody is a helper that marshals v to JSON and returns the body bytes.
func batchBody(t *testing.T, v any) *strings.Reader {
	t.Helper()
	b, err := json.Marshal(v, jsonopt.Write)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return strings.NewReader(string(b))
}

// TestBatchCreateTasks_SelfRefRejected verifies that a task depending on its own
// ref is rejected with 422 by the topo sort (the self-loop leaves inDegree > 0),
// not by a separate self-dependency guard.
func TestBatchCreateTasks_SelfRefRejected(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	body := batchBody(t, map[string]any{
		"tasks": []map[string]any{
			{"ref": "a", "prompt": "task A", "depends_on_refs": []string{"a"}},
		},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/tasks/batch", body)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.BatchCreateTasks(w, req)

	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for self-ref, got %d: %s", w.Code, w.Body.String())
	}
	var resp map[string]any
	_ = json.UnmarshalRead(w.Body, &resp, jsonopt.Read)
	if e, _ := resp["error"].(map[string]any); e["code"] != "task_dependency_cycle" {
		t.Errorf("expected a refusal for the cycle, got %v", resp["error"])
	}
}

// TestBatchCreateTasks_DuplicateRef verifies 400 when two tasks share the same ref.
func TestBatchCreateTasks_DuplicateRef(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	body := batchBody(t, map[string]any{
		"tasks": []map[string]any{
			{"ref": "foo", "prompt": "task 1"},
			{"ref": "foo", "prompt": "task 2"},
		},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/tasks/batch", body)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.BatchCreateTasks(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
	}
}

// TestBatchCreateTasks_UnknownRef verifies 400 when depends_on_refs contains
// a ref that is neither a known batch ref nor a valid UUID.
func TestBatchCreateTasks_UnknownRef(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	body := batchBody(t, map[string]any{
		"tasks": []map[string]any{
			{"ref": "a", "prompt": "task A", "depends_on_refs": []string{"nonexistent"}},
		},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/tasks/batch", body)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.BatchCreateTasks(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
	}
}

// TestBatchCreateTasks_EmptyBatch verifies 400 for an empty tasks array.
func TestBatchCreateTasks_EmptyBatch(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	body := batchBody(t, map[string]any{"tasks": []any{}})
	req := httptest.NewRequest(http.MethodPost, "/api/tasks/batch", body)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.BatchCreateTasks(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// ScheduledAt — tryAutoPromote integration tests
// ─────────────────────────────────────────────────────────────────────────────

// TestTryAutoPromote_SkipsFutureButPromotesUnscheduled verifies that when a
// future-scheduled task and an unscheduled task both exist in the backlog, only
// the unscheduled one is promoted.
func TestTryAutoPromote_SkipsFutureButPromotesUnscheduled(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithEnv(t)
	h.autoimplement.Store(true)

	ctx := context.Background()

	// Future-scheduled task at lower position (higher priority by default).
	scheduled, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "future scheduled"})
	_ = h.store.UpdateTaskPosition(ctx, scheduled.ID, 0)

	future := time.Now().Add(1 * time.Hour)
	if err := h.store.EditTask(ctx, scheduled.ID, store.TaskEdit{Schedule: &store.Schedule{At: &future}}); err != nil {
		t.Fatalf("EditTask: %v", err)
	}

	// Unscheduled task at higher position (lower priority).
	unscheduled, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "unscheduled"})
	_ = h.store.UpdateTaskPosition(ctx, unscheduled.ID, 1)

	h.tryAutoPromote(ctx)

	scheduledGot, _ := h.store.GetTask(ctx, scheduled.ID)
	unscheduledGot, _ := h.store.GetTask(ctx, unscheduled.ID)

	if scheduledGot.Status != store.TaskStatusBacklog {
		t.Errorf("future-scheduled task should remain backlog, got %s", scheduledGot.Status)
	}
	if !hasStarted(unscheduledGot.Status) {
		t.Errorf("unscheduled task should be promoted, got %s", unscheduledGot.Status)
	}
}

// TestUpdateTask_ClearScheduledAt verifies that PATCH with scheduled_at: null
// clears the schedule.
func TestUpdateTask_ClearScheduledAt(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithEnv(t)
	ctx := context.Background()

	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "sched clear"})
	future := time.Now().Add(2 * time.Hour)
	_ = h.store.EditTask(ctx, task.ID, store.TaskEdit{Schedule: &store.Schedule{At: &future}})

	body := `{"scheduled_at":null}`
	req := httptest.NewRequest(http.MethodPatch, "/api/tasks/"+task.ID.String(), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.UpdateTask(w, req, task.ID)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	got, err := h.store.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ScheduledAt != nil {
		t.Errorf("expected ScheduledAt to be cleared, got %v", got.ScheduledAt)
	}
}

// TestUpdateTask_PatchModelOverride verifies that PATCH with {"model":"claude-haiku-4-5"}
// persists ModelOverride on the task.
func TestUpdateTask_PatchModelOverride(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test model override"})

	body := `{"model":"claude-haiku-4-5"}`
	req := httptest.NewRequest(http.MethodPatch, "/api/tasks/"+task.ID.String(), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.UpdateTask(w, req, task.ID)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	got, err := h.store.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ModelOverride == nil {
		t.Fatal("expected ModelOverride to be set, got nil")
	}
	if *got.ModelOverride != "claude-haiku-4-5" {
		t.Errorf("expected ModelOverride 'claude-haiku-4-5', got %q", *got.ModelOverride)
	}
}

// TestUpdateTask_PatchModelOverrideClear verifies that PATCH with {"model":""}
// clears ModelOverride (sets to nil).
func TestUpdateTask_PatchModelOverrideClear(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test model clear"})
	// Pre-set a model override.
	if err := h.store.EditTask(ctx, task.ID, store.TaskEdit{Model: new("claude-opus-4-6")}); err != nil {
		t.Fatalf("pre-set model override: %v", err)
	}

	body := `{"model":""}`
	req := httptest.NewRequest(http.MethodPatch, "/api/tasks/"+task.ID.String(), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.UpdateTask(w, req, task.ID)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	got, err := h.store.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ModelOverride != nil {
		t.Errorf("expected ModelOverride to be nil after clearing, got %q", *got.ModelOverride)
	}
}

// callBatchCreate is a test helper that posts a raw JSON body to BatchCreateTasks
// and returns the response recorder.
func callBatchCreate(t *testing.T, h *Board, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/tasks/batch", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.BatchCreateTasks(w, req)
	return w
}

// storeTaskCount returns the number of tasks currently in the store.
func storeTaskCount(t *testing.T, h *Board) int {
	t.Helper()
	tasks := h.store.ListTasks(context.Background(), true)
	return len(tasks)
}

// TestBatchCreateTasks_SuccessABCTopologicalOrder verifies that a batch of three
// tasks with A→B→C dependency chain is accepted, all tasks are created, the
// response is 201 with tasks in INPUT order, and dependency IDs are resolved.
func TestBatchCreateTasks_SuccessABCTopologicalOrder(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	body := `{"tasks":[
		{"ref":"A","prompt":"do A","depends_on_refs":["B"]},
		{"ref":"B","prompt":"do B","depends_on_refs":["C"]},
		{"ref":"C","prompt":"do C"}
	]}`
	w := callBatchCreate(t, h, body)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}

	var resp struct {
		Tasks   []store.Task      `json:"tasks"`
		RefToID map[string]string `json:"ref_to_id"`
	}
	if err := json.UnmarshalRead(w.Body, &resp, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}

	// Tasks must come back in input order (A, B, C).
	if len(resp.Tasks) != 3 {
		t.Fatalf("expected 3 tasks, got %d", len(resp.Tasks))
	}
	if resp.Tasks[0].Prompt != "do A" {
		t.Errorf("task[0] prompt: want %q, got %q", "do A", resp.Tasks[0].Prompt)
	}
	if resp.Tasks[1].Prompt != "do B" {
		t.Errorf("task[1] prompt: want %q, got %q", "do B", resp.Tasks[1].Prompt)
	}
	if resp.Tasks[2].Prompt != "do C" {
		t.Errorf("task[2] prompt: want %q, got %q", "do C", resp.Tasks[2].Prompt)
	}

	// Verify ref_to_id contains entries for all three refs.
	for _, ref := range []string{"A", "B", "C"} {
		if _, ok := resp.RefToID[ref]; !ok {
			t.Errorf("ref_to_id missing key %q", ref)
		}
	}

	// Verify dependency IDs are resolved correctly.
	idA := resp.Tasks[0].ID.String()
	idB := resp.Tasks[1].ID.String()
	idC := resp.Tasks[2].ID.String()

	if len(resp.Tasks[0].DependsOn) != 1 || resp.Tasks[0].DependsOn[0] != idB {
		t.Errorf("task A should depend on B (%s), got %v", idB, resp.Tasks[0].DependsOn)
	}
	if len(resp.Tasks[1].DependsOn) != 1 || resp.Tasks[1].DependsOn[0] != idC {
		t.Errorf("task B should depend on C (%s), got %v", idC, resp.Tasks[1].DependsOn)
	}
	if len(resp.Tasks[2].DependsOn) != 0 {
		t.Errorf("task C should have no deps, got %v", resp.Tasks[2].DependsOn)
	}

	// ref_to_id values must match the returned task IDs.
	if resp.RefToID["A"] != idA {
		t.Errorf("ref_to_id[A]: want %s, got %s", idA, resp.RefToID["A"])
	}
	if resp.RefToID["B"] != idB {
		t.Errorf("ref_to_id[B]: want %s, got %s", idB, resp.RefToID["B"])
	}
	if resp.RefToID["C"] != idC {
		t.Errorf("ref_to_id[C]: want %s, got %s", idC, resp.RefToID["C"])
	}

	// All three tasks must be in the store.
	if storeTaskCount(t, h) != 3 {
		t.Errorf("expected 3 tasks in store, got %d", storeTaskCount(t, h))
	}
}

// --- Atomic creation tests ---

// TestCreateTask_ReturnsSandboxBudgetAndScheduleInBody verifies that the
// 201 response body already contains sandbox, budget, and schedule fields
// without requiring a subsequent fetch.
func TestCreateTask_ReturnsSandboxBudgetAndScheduleInBody(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	futureTime := time.Now().Add(2 * time.Hour).Truncate(time.Second).UTC()

	body, _ := json.Marshal(map[string]any{
		"prompt":       "atomic creation test",
		"budget":       map[string]any{"cost_usd": 5.5, "tokens": 1000},
		"scheduled_at": futureTime,
	}, jsonopt.Write)
	req := httptest.NewRequest(http.MethodPost, "/api/tasks", strings.NewReader(string(body)))
	w := httptest.NewRecorder()
	h.CreateTask(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
	var task store.Task
	if err := json.UnmarshalRead(w.Body, &task, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if want := (store.Budget{CostUSD: 5.5, Tokens: 1000}); task.Budget != want {
		t.Errorf("budget: want %+v, got %+v", want, task.Budget)
	}
	if task.ScheduledAt == nil {
		t.Fatal("scheduled_at: expected non-nil in response")
	}
	if !task.ScheduledAt.Equal(futureTime) {
		t.Errorf("scheduled_at: want %v, got %v", futureTime, *task.ScheduledAt)
	}
}

// Creation delta tests isolate the synchronous write from the title worker's
// intentional start/finish notifications, covered by runner title tests.
type creationOnlyRunner struct{ runner.Interface }

func (creationOnlyRunner) GenerateTitleBackground(uuid.UUID, string) {}

// TestCreateTask_EmitsOnlyOneDelta verifies that creating a fully configured
// task (sandbox + budget + schedule) emits exactly one SSE delta, not one per
// post-create update call.
func TestCreateTask_EmitsOnlyOneDelta(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	h.runner = creationOnlyRunner{h.runner}

	subID, deltaCh := h.store.Subscribe()
	defer h.store.Unsubscribe(subID)

	futureTime := time.Now().Add(2 * time.Hour)
	body, _ := json.Marshal(map[string]any{
		"prompt":       "delta count test",
		"budget":       map[string]any{"cost_usd": 3.0, "tokens": 500},
		"scheduled_at": futureTime,
	}, jsonopt.Write)
	req := httptest.NewRequest(http.MethodPost, "/api/tasks", strings.NewReader(string(body)))
	w := httptest.NewRecorder()
	h.CreateTask(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}

	// Drain the channel for a short window and count deltas.
	count := 0
	deadline := time.After(50 * time.Millisecond)
drain:
	for {
		select {
		case <-deltaCh:
			count++
		case <-deadline:
			break drain
		}
	}

	if count != 1 {
		t.Errorf("expected exactly 1 SSE delta for task creation, got %d", count)
	}
}

// TestBatchCreateTasks_EmitsOneDeltaPerTask verifies that each batch task
// emits exactly one SSE delta.
func TestBatchCreateTasks_EmitsOneDeltaPerTask(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	h.runner = creationOnlyRunner{h.runner}

	subID, deltaCh := h.store.Subscribe()
	defer h.store.Unsubscribe(subID)

	body := `{"tasks":[
		{"ref":"X","prompt":"task X"},
		{"ref":"Y","prompt":"task Y","depends_on_refs":["X"]}
	]}`
	req := httptest.NewRequest(http.MethodPost, "/api/tasks/batch", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.BatchCreateTasks(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}

	count := 0
	deadline := time.After(50 * time.Millisecond)
drain2:
	for {
		select {
		case <-deltaCh:
			count++
		case <-deadline:
			break drain2
		}
	}

	// 2 tasks → exactly 2 creation deltas (no extra update deltas).
	if count != 2 {
		t.Errorf("expected exactly 2 SSE deltas for 2-task batch, got %d", count)
	}
}

// TestCreateTask_ScheduledTaskNotAutoPromotedBeforeScheduledAt verifies that
// a task's ScheduledAt is persisted atomically at creation time, so
// tryAutoPromote cannot promote it before the schedule fires.
func TestCreateTask_ScheduledTaskNotAutoPromotedBeforeScheduledAt(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	h.SetAutoimplement(true)

	futureTime := time.Now().Add(24 * time.Hour)
	body, _ := json.Marshal(map[string]any{
		"prompt":       "scheduled task",
		"scheduled_at": futureTime,
	}, jsonopt.Write)
	req := httptest.NewRequest(http.MethodPost, "/api/tasks", strings.NewReader(string(body)))
	w := httptest.NewRecorder()
	h.CreateTask(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
	var created store.Task
	if err := json.UnmarshalRead(w.Body, &created, jsonopt.Read); err != nil {
		t.Fatalf("decode created: %v", err)
	}
	// ScheduledAt must be present in the response body immediately.
	if created.ScheduledAt == nil {
		t.Fatal("scheduled_at not set in create response — task could be auto-promoted immediately")
	}

	// Auto-promote must not advance the task to in_progress.
	h.tryAutoPromote(context.Background())

	got, err := h.store.GetTask(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	if got.Status != store.TaskStatusBacklog {
		t.Errorf("scheduled task was auto-promoted before scheduled_at: status=%s", got.Status)
	}
}

// TestWatcherBreaker_RecordSuccessResets verifies that recordSuccess resets
// the failure counter and closes the breaker.
func TestWatcherBreaker_RecordSuccessResets(t *testing.T) {
	t.Parallel()
	wb := newWatcherBreaker()

	wb.recordFailure(nil, "error 1")
	wb.recordFailure(nil, "error 2")

	if f := wb.breaker.Failures(); f != 2 {
		t.Errorf("expected failures=2, got %d", f)
	}
	if !wb.isOpen() {
		t.Error("expected breaker to be open after failures")
	}

	wb.recordSuccess()

	if f := wb.breaker.Failures(); f != 0 {
		t.Errorf("expected failures=0 after recordSuccess, got %d", f)
	}
	if wb.isOpen() {
		t.Error("expected breaker to be closed after recordSuccess")
	}
}

// TestGetWorkspace_IncludesWatcherHealth verifies that the state of a workspace has
// a watcher_health array with all watcher entries.
func TestGetWorkspace_IncludesWatcherHealth(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	h.GetWorkspace(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var resp map[string]any
	if err := json.UnmarshalRead(w.Body, &resp, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}

	healthRaw, ok := resp["watcher_health"]
	if !ok {
		t.Fatal("expected watcher_health in the answer")
	}
	health, ok := healthRaw.([]any)
	if !ok {
		t.Fatalf("expected watcher_health to be an array, got %T", healthRaw)
	}

	wantNames := []string{"auto-promote", "auto-retry", "auto-test", "auto-submit", "auto-sync", "auto-review", "host"}
	if len(health) != len(wantNames) {
		t.Fatalf("expected %d watcher health entries, got %d", len(wantNames), len(health))
	}

	for i, entry := range health {
		m, ok := entry.(map[string]any)
		if !ok {
			t.Errorf("entry %d: expected map, got %T", i, entry)
			continue
		}
		if m["name"] != wantNames[i] {
			t.Errorf("entry %d: expected name=%q, got %q", i, wantNames[i], m["name"])
		}
		healthy, ok := m["healthy"].(bool)
		if !ok {
			t.Errorf("entry %d: expected healthy bool, got %T", i, m["healthy"])
		} else if !healthy {
			t.Errorf("entry %d: expected healthy=true by default, got false", i)
		}
	}

	// Open one breaker and verify it is reflected in the health report.
	h.breakers["auto-sync"].recordFailure(nil, "test failure")

	req2 := httptest.NewRequest(http.MethodGet, "/", nil)
	w2 := httptest.NewRecorder()
	h.GetWorkspace(w2, req2)

	var resp2 map[string]any
	if err := json.UnmarshalRead(w2.Body, &resp2, jsonopt.Read); err != nil {
		t.Fatalf("decode 2: %v", err)
	}
	health2 := resp2["watcher_health"].([]any)
	for _, entry := range health2 {
		m := entry.(map[string]any)
		if m["name"] == "auto-sync" {
			if m["healthy"].(bool) {
				t.Error("expected auto-sync to be unhealthy after opening breaker")
			}
			if m["last_reason"] != "test failure" {
				t.Errorf("expected last_reason=%q, got %q", "test failure", m["last_reason"])
			}
		}
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// SearchTasks
// ─────────────────────────────────────────────────────────────────────────────

// TestSearchTasks_ShortQuery verifies that q < 2 runes returns 400.
func TestSearchTasks_ShortQuery(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	req := httptest.NewRequest(http.MethodGet, "/api/tasks/search?q=a", nil)
	w := httptest.NewRecorder()
	h.SearchTasks(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for short query, got %d", w.Code)
	}
}

// TestSearchTasks_MatchesPrompt verifies that a query matching a task's prompt is returned.
func TestSearchTasks_MatchesPrompt(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	_, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "fix authentication bug in login"})
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/tasks/search?q=authentication", nil)
	w := httptest.NewRecorder()
	h.SearchTasks(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
	var results []any
	if err := json.UnmarshalRead(w.Body, &results, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(results) == 0 {
		t.Error("expected at least 1 result for matching query")
	}
}

// TestUpdateTask_SetTagsEmpty verifies that an empty tags slice clears existing tags.
func TestUpdateTask_SetTagsEmpty(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "tagged task"})

	// First, set some tags.
	_ = h.store.UpdateTaskTags(ctx, task.ID, []string{"old-tag"})

	body := `{"tags": []}`
	req := httptest.NewRequest(http.MethodPatch, "/api/tasks/"+task.ID.String(), strings.NewReader(body))
	w := httptest.NewRecorder()
	h.UpdateTask(w, req, task.ID)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var updated store.Task
	_ = json.UnmarshalRead(w.Body, &updated, jsonopt.Read)

	if len(updated.Tags) != 0 {
		t.Errorf("expected empty tags, got %v", updated.Tags)
	}
}

// --- Orphaned dependency cleanup tests ---

// TestDeleteTask_ClearsOrphanedDependency verifies that deleting task A via the
// handler removes A from B.DependsOn so B is no longer permanently blocked.
func TestDeleteTask_ClearsOrphanedDependency(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()

	a, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "a"})
	b, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "b", DependsOn: []string{a.ID.String()}})

	req := httptest.NewRequest(http.MethodDelete, "/api/tasks/"+a.ID.String(), nil)
	w := httptest.NewRecorder()
	h.DeleteTask(w, req, a.ID)

	if w.Code != http.StatusNoContent {
		t.Fatalf("DeleteTask: expected 204, got %d: %s", w.Code, w.Body.String())
	}

	got, err := h.store.GetTask(ctx, b.ID)
	if err != nil {
		t.Fatalf("GetTask B: %v", err)
	}
	if len(got.DependsOn) != 0 {
		t.Errorf("expected B.DependsOn to be empty after A deleted, got %v", got.DependsOn)
	}
}

// TestCancelTask_RemovesOnlyOrphanedEntry verifies that when C depends on both A
// and B, cancelling A removes only A from C.DependsOn while leaving B intact.
func TestCancelTask_RemovesOnlyOrphanedEntry(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()

	a, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "a"})
	b, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "b"})
	c, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "c", DependsOn: []string{a.ID.String(), b.ID.String()}})

	w := patchTaskAction(t, h, a.ID, `{"status":"cancelled"}`)

	if w.Code != http.StatusOK {
		t.Fatalf("CancelTask: expected 200, got %d: %s", w.Code, w.Body.String())
	}

	got, err := h.store.GetTask(ctx, c.ID)
	if err != nil {
		t.Fatalf("GetTask C: %v", err)
	}
	if len(got.DependsOn) != 1 || got.DependsOn[0] != b.ID.String() {
		t.Errorf("expected C.DependsOn=[%s], got %v", b.ID, got.DependsOn)
	}
}

// TestAutoPromote_PromotesAfterOrphanedDepCleared verifies that after A and B are
// both cancelled (removing them from C.DependsOn), the auto-promoter promotes C.
func TestAutoPromote_PromotesAfterOrphanedDepCleared(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	h.SetAutoimplement(true)
	ctx := context.Background()

	a, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "a"})
	b, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "b"})
	c, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "c", DependsOn: []string{a.ID.String(), b.ID.String()}})

	// Cancel A — C.DependsOn should become [B].
	w := patchTaskAction(t, h, a.ID, `{"status":"cancelled"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("CancelTask A: expected 200, got %d", w.Code)
	}

	// Auto-promoter should NOT promote C yet because B is still blocking.
	h.tryAutoPromote(ctx)
	cTask, _ := h.store.GetTask(ctx, c.ID)
	if cTask.Status != store.TaskStatusBacklog {
		t.Errorf("expected C still in backlog (B not done), got %s", cTask.Status)
	}

	// Complete B.
	_ = h.store.ForceUpdateTaskStatus(ctx, b.ID, store.TaskStatusDone)

	// Auto-promoter should now promote C (no remaining deps).
	h.tryAutoPromote(ctx)
	cTask, _ = h.store.GetTask(ctx, c.ID)
	if cTask.Status == store.TaskStatusBacklog {
		t.Errorf("expected C promoted after B done, still in backlog")
	}
}

func TestPatchTask_RejectedWhenLocked(t *testing.T) {
	t.Parallel()
	h := newAgentSessionHandlerWithThreads(t)
	ctx := context.Background()

	task, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "lock test"})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	// Pin the thread to this task and start an in-flight turn.
	tm := h.agentSession.Sessions()
	threads := tm.List(false)
	if len(threads) == 0 {
		t.Fatal("expected at least one thread")
	}
	threadID := threads[0].ID
	cs, _ := tm.Store(threadID)
	_ = cs.SaveSession(agentsession.ResumeInfo{FocusedTask: task.ID.String()})
	defer beginTurn(t, h.agentSession, threadID).End()

	// Attempt to move the task to in_progress — should be rejected with 409.
	body := `{"status":"in_progress"}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("PATCH", "/api/tasks/"+task.ID.String(), strings.NewReader(body))
	req.SetPathValue("id", task.ID.String())
	h.UpdateTask(rec, req, task.ID)

	wantResponse(t, rec, http.StatusConflict, `"code":"task_chat_busy"`)
	wantResponse(t, rec, http.StatusConflict, `"thread_id":"`+threadID+`"`)

	// Task must still be in backlog.
	got, _ := h.store.GetTask(ctx, task.ID)
	if got.Status != store.TaskStatusBacklog {
		t.Errorf("task status = %q, want backlog after rejected transition", got.Status)
	}
}
