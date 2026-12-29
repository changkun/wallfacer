// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
)

// --- GetOversight ---

func TestGetOversight_PendingWhenNoFile(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test"})

	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/oversight", nil)
	w := httptest.NewRecorder()
	h.GetOversight(w, req, task.ID)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var oversight store.TaskOversight
	if err := json.UnmarshalRead(w.Body, &oversight, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if oversight.Status != store.OversightStatusPending {
		t.Errorf("expected pending oversight status, got %s", oversight.Status)
	}
}

// --- GetOversight ?phase=test ---

func TestGetOversight_TestPhase_PendingWhenNoFile(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test"})

	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/oversight?phase=test", nil)
	w := httptest.NewRecorder()
	h.GetOversight(w, req, task.ID)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var oversight store.TaskOversight
	_ = json.UnmarshalRead(w.Body, &oversight, jsonopt.Read)

	if oversight.Status != store.OversightStatusPending {
		t.Errorf("expected pending, got %s", oversight.Status)
	}
}

// TestGetOversight_OfATest answers with the summary of a test, which agents made of their own at
// an earlier time.
func TestGetOversight_OfATest(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test"})

	implOversight := store.TaskOversight{
		Status: store.OversightStatusReady,
		Phases: []store.OversightPhase{{Title: "Impl", Summary: "impl summary"}},
	}
	if err := h.store.SaveOversight(task.ID, implOversight); err != nil {
		t.Fatalf("save impl oversight: %v", err)
	}
	saved := `{"status":"ready","phases":[{"title":"Test","summary":"test summary"}]}`
	if err := os.WriteFile(filepath.Join(h.store.DataDir(), task.ID.String(), "oversight-test.json"), []byte(saved), 0o600); err != nil {
		t.Fatal(err)
	}

	// phase=test must return the test summary, not the impl summary.
	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/oversight?phase=test", nil)
	w := httptest.NewRecorder()
	h.GetOversight(w, req, task.ID)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var resp store.TaskOversight
	_ = json.UnmarshalRead(w.Body, &resp, jsonopt.Read)
	if got := resp.Phases[0].Summary; got != "test summary" {
		t.Errorf("phase=test summary: want %q, got %q", "test summary", got)
	}

	// No phase param defaults to impl.
	req = httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/oversight", nil)
	w = httptest.NewRecorder()
	h.GetOversight(w, req, task.ID)
	_ = json.UnmarshalRead(w.Body, &resp, jsonopt.Read)
	if got := resp.Phases[0].Summary; got != "impl summary" {
		t.Errorf("default phase summary: want %q, got %q", "impl summary", got)
	}
}

// --- GenerateMissingOversight ---

func TestGenerateMissingOversight_SkipsAlreadyReady(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "done task"})
	_ = h.store.UpdateTaskResult(ctx, task.ID, "done", "sess", "end_turn", 1)

	_ = h.store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusDone)

	// Set oversight to ready.
	_ = h.store.SaveOversight(task.ID, store.TaskOversight{

		Status: store.OversightStatusReady,
		Phases: []store.OversightPhase{{Title: "Done", Summary: "Already generated"}},
	})

	req := httptest.NewRequest(http.MethodPost, "/api/tasks/generate-oversight", nil)
	w := httptest.NewRecorder()
	h.GenerateMissingOversight(w, req)

	var resp map[string]any
	_ = json.UnmarshalRead(w.Body, &resp, jsonopt.Read)

	if queued, ok := resp["queued"].(float64); !ok || queued != 0 {
		t.Errorf("expected queued=0 (already ready), got %v", resp["queued"])
	}
}

func TestGenerateMissingOversight_QueuesEligibleTasks(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()

	// Task done with turns — oversight is pending (no file).
	task1, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "task 1"})
	_ = h.store.UpdateTaskResult(ctx, task1.ID, "done", "sess1", "end_turn", 2)

	_ = h.store.ForceUpdateTaskStatus(ctx, task1.ID, store.TaskStatusDone)

	task2, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "task 2"})
	_ = h.store.UpdateTaskResult(ctx, task2.ID, "done", "sess2", "end_turn", 1)

	_ = h.store.ForceUpdateTaskStatus(ctx, task2.ID, store.TaskStatusWaiting)

	req := httptest.NewRequest(http.MethodPost, "/api/tasks/generate-oversight", nil)
	w := httptest.NewRecorder()
	h.GenerateMissingOversight(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var resp map[string]any
	_ = json.UnmarshalRead(w.Body, &resp, jsonopt.Read)

	if total, ok := resp["total_without_oversight"].(float64); !ok || total != 2 {
		t.Errorf("expected total_without_oversight=2, got %v", resp["total_without_oversight"])
	}

	// A server that stops waits for the summaries it was asked for.
	h.runner.(*runner.Runner).Shutdown()
	for _, id := range []uuid.UUID{task1.ID, task2.ID} {
		o, err := h.store.GetOversight(id)
		if err != nil || (o.Status != store.OversightStatusFailed && o.Status != store.OversightStatusReady) {
			t.Errorf("oversight after the shutdown = %+v, %v, want a finished attempt", o, err)
		}
	}
}

func TestGenerateMissingOversight_LimitParam(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()

	for range 4 {
		task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "task"})
		_ = h.store.UpdateTaskResult(ctx, task.ID, "done", "sess", "end_turn", 1)

		_ = h.store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusDone)

	}

	req := httptest.NewRequest(http.MethodPost, "/api/tasks/generate-oversight?limit=2", nil)
	w := httptest.NewRecorder()
	h.GenerateMissingOversight(w, req)

	var resp map[string]any
	_ = json.UnmarshalRead(w.Body, &resp, jsonopt.Read)

	if queued, ok := resp["queued"].(float64); !ok || queued != 2 {
		t.Errorf("expected queued=2, got %v", resp["queued"])
	}
	if total, ok := resp["total_without_oversight"].(float64); !ok || total != 4 {
		t.Errorf("expected total_without_oversight=4, got %v", resp["total_without_oversight"])
	}
}

func TestGenerateMissingOversight_SkipsZeroTurns(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()

	// Done task but 0 turns.
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "task with no turns"})
	_ = h.store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusDone)

	// Turns remain 0 (not updated via UpdateTaskResult).

	req := httptest.NewRequest(http.MethodPost, "/api/tasks/generate-oversight", nil)
	w := httptest.NewRecorder()
	h.GenerateMissingOversight(w, req)

	var resp map[string]any
	_ = json.UnmarshalRead(w.Body, &resp, jsonopt.Read)

	if queued, ok := resp["queued"].(float64); !ok || queued != 0 {
		t.Errorf("expected queued=0 for zero-turn task, got %v", resp["queued"])
	}
}
