// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
)

// TestListSummaries_Empty verifies that ListSummaries returns an empty JSON
// array when no tasks have summary.json files.
func TestListSummaries_Empty(t *testing.T) {
	h := newTestHandler(t)
	req := httptest.NewRequest(http.MethodGet, "/api/tasks/summaries", nil)
	w := httptest.NewRecorder()
	h.ListSummaries(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var summaries []store.TaskSummary
	if err := json.UnmarshalRead(w.Body, &summaries, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(summaries) != 0 {
		t.Errorf("expected empty slice, got %d summaries", len(summaries))
	}
}

// TestListSummaries_WithSavedSummary verifies that ListSummaries returns a
// summary that was written to disk via Store.SaveSummary.
func TestListSummaries_WithSavedSummary(t *testing.T) {
	h := newTestHandler(t)
	ctx := context.Background()

	task, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "summary task", Timeout: 15})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	summary := store.TaskSummary{
		TaskID:      task.ID,
		Title:       "summary task",
		Status:      store.TaskStatusDone,
		CompletedAt: time.Now(),
		CreatedAt:   time.Now(),
	}
	if err := h.store.SaveSummary(task.ID, summary); err != nil {
		t.Fatalf("SaveSummary: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/tasks/summaries", nil)
	w := httptest.NewRecorder()
	h.ListSummaries(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var summaries []store.TaskSummary
	if err := json.UnmarshalRead(w.Body, &summaries, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(summaries) != 1 {
		t.Fatalf("expected 1 summary, got %d", len(summaries))
	}
	if summaries[0].TaskID != task.ID {
		t.Errorf("summary TaskID mismatch: got %s, want %s", summaries[0].TaskID, task.ID)
	}
}

// TestRestoreTask_NotFound verifies that PATCH {deleted:false} returns 500
// when the task ID does not correspond to a deleted task.
func TestRestoreTask_NotFound(t *testing.T) {
	h := newTestHandler(t)
	w := patchTaskAction(t, h, uuid.New(), `{"deleted":false}`)
	if w.Code != http.StatusInternalServerError {
		t.Errorf("expected 500 for unknown task ID, got %d", w.Code)
	}
}

// TestRestoreTask_Success verifies that RestoreTask removes the tombstone and
// makes the task reappear in the active task list.
func TestRestoreTask_Success(t *testing.T) {
	h := newTestHandler(t)
	ctx := context.Background()

	task, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "restore me", Timeout: 15})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err := h.store.DeleteTask(ctx, task.ID, ""); err != nil {
		t.Fatalf("DeleteTask: %v", err)
	}

	// Confirm it appears as deleted.
	deleted, err := h.store.ListDeletedTasks(ctx)
	if err != nil || len(deleted) != 1 {
		t.Fatalf("expected 1 deleted task before restore, got %d (err=%v)", len(deleted), err)
	}

	w := patchTaskAction(t, h, task.ID, `{"deleted":false}`)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	// Task should now be active again.
	tasks, err := h.store.ListTasks(ctx, false)
	if err != nil {
		t.Fatalf("ListTasks: %v", err)
	}
	found := false
	for _, tsk := range tasks {
		if tsk.ID == task.ID {
			found = true
			break
		}
	}
	if !found {
		t.Error("restored task did not reappear in active task list")
	}

	// And it should no longer appear in deleted list.
	deleted, err = h.store.ListDeletedTasks(ctx)
	if err != nil {
		t.Fatalf("ListDeletedTasks after restore: %v", err)
	}
	if len(deleted) != 0 {
		t.Errorf("expected 0 deleted tasks after restore, got %d", len(deleted))
	}
}

// TestFilterByFailureCategory_MatchesCorrectly verifies that
// filterByFailureCategory returns only tasks whose FailureCategory matches the
// requested category.
func TestFilterByFailureCategory_MatchesCorrectly(t *testing.T) {
	tasks := []store.Task{
		{ID: uuid.New(), FailureCategory: store.FailureCategoryTimeout},
		{ID: uuid.New(), FailureCategory: store.FailureCategoryBudget},
		{ID: uuid.New(), FailureCategory: store.FailureCategoryTimeout},
		{ID: uuid.New(), FailureCategory: store.FailureCategoryUnknown},
	}

	got := filterByFailureCategory(tasks, store.FailureCategoryTimeout)
	if len(got) != 2 {
		t.Fatalf("expected 2 timeout tasks, got %d", len(got))
	}
	for _, tsk := range got {
		if tsk.FailureCategory != store.FailureCategoryTimeout {
			t.Errorf("unexpected FailureCategory in result: %s", tsk.FailureCategory)
		}
	}
}

// TestFilterByFailureCategory_EmptyInput verifies that a nil input returns a
// non-nil empty slice.
func TestFilterByFailureCategory_EmptyInput(t *testing.T) {
	got := filterByFailureCategory(nil, store.FailureCategoryTimeout)
	if got == nil {
		t.Error("expected non-nil slice from nil input")
	}
	if len(got) != 0 {
		t.Errorf("expected 0 results for nil input, got %d", len(got))
	}
}

// TestFilterByFailureCategory_NoMatch verifies that no tasks are returned when
// none match the requested category.
func TestFilterByFailureCategory_NoMatch(t *testing.T) {
	tasks := []store.Task{
		{ID: uuid.New(), FailureCategory: store.FailureCategoryBudget},
		{ID: uuid.New(), FailureCategory: store.FailureCategoryWorktree},
	}
	got := filterByFailureCategory(tasks, store.FailureCategoryTimeout)
	if len(got) != 0 {
		t.Errorf("expected 0 results, got %d", len(got))
	}
}

// TestFilterByFailureCategory_ViaListTasksHandler verifies that the
// failure_category query parameter on ListTasks correctly filters tasks through
// the full handler path, covering the filterByFailureCategory call site.
func TestFilterByFailureCategory_ViaListTasksHandler(t *testing.T) {
	h := newTestHandler(t)
	ctx := context.Background()

	task1, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "timeout task", Timeout: 15})
	if err != nil {
		t.Fatal(err)
	}
	task2, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "budget task", Timeout: 15})
	if err != nil {
		t.Fatal(err)
	}

	if err := h.store.SetTaskFailureCategory(ctx, task1.ID, store.FailureCategoryTimeout); err != nil {
		t.Fatalf("SetTaskFailureCategory timeout: %v", err)
	}
	if err := h.store.SetTaskFailureCategory(ctx, task2.ID, store.FailureCategoryBudget); err != nil {
		t.Fatalf("SetTaskFailureCategory budget: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/tasks?failure_category=timeout", nil)
	w := httptest.NewRecorder()
	h.ListTasks(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var tasks []store.Task
	if err := json.UnmarshalRead(w.Body, &tasks, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(tasks) != 1 {
		t.Fatalf("expected 1 timeout task, got %d", len(tasks))
	}
	if tasks[0].ID != task1.ID {
		t.Errorf("unexpected task in filtered result: %s", tasks[0].ID)
	}
}

// --- ListTasks pagination tests ---
