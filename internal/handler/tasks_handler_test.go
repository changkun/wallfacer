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

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
)

// TestListSummaries_Empty verifies that ListSummaries returns an empty JSON
// array when no tasks have summary.json files.
func TestListSummaries_Empty(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()

	task, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "summary task"})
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

// TestFilterByFailureCategory_EmptyInput verifies that a nil input returns a
// non-nil empty slice.
func TestFilterByFailureCategory_EmptyInput(t *testing.T) {
	t.Parallel()
	got := filterByFailureCategory(nil, store.FailureCategoryTimeout)
	if got == nil {
		t.Error("expected non-nil slice from nil input")
	}
	if len(got) != 0 {
		t.Errorf("expected 0 results for nil input, got %d", len(got))
	}
}

// TestFilterByFailureCategory_ViaListTasksHandler verifies that the
// failure_category query parameter on ListTasks correctly filters tasks through
// the full handler path, covering the filterByFailureCategory call site.
func TestFilterByFailureCategory_ViaListTasksHandler(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()

	task1, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "timeout task"})
	if err != nil {
		t.Fatal(err)
	}
	task2, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "budget task"})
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
