// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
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

func TestGetOversight_TestPhase_ReturnsStoredOversight(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test"})

	saved := store.TaskOversight{
		Status: store.OversightStatusReady,
		Phases: []store.OversightPhase{{Title: "Test Phase", Summary: "Test passed"}},
	}
	if err := h.store.SaveTestOversight(task.ID, saved); err != nil {
		t.Fatalf("save test oversight: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/oversight?phase=test", nil)
	w := httptest.NewRecorder()
	h.GetOversight(w, req, task.ID)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var resp store.TaskOversight
	_ = json.UnmarshalRead(w.Body, &resp, jsonopt.Read)

	if resp.Status != store.OversightStatusReady {
		t.Errorf("expected ready, got %s", resp.Status)
	}
	if len(resp.Phases) == 0 || resp.Phases[0].Summary != "Test passed" {
		t.Errorf("expected phase summary 'Test passed', got %+v", resp.Phases)
	}
}

// TestGetOversight_TestPhase_ServedByBaseRoute confirms the test-phase summary
// is reachable through the unified base route + ?phase=test, replacing the
// removed /oversight/test endpoint. Regression guard for the route collapse.
func TestGetOversight_TestPhase_ServedByBaseRoute(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test"})

	implOversight := store.TaskOversight{
		Status: store.OversightStatusReady,
		Phases: []store.OversightPhase{{Title: "Impl", Summary: "impl summary"}},
	}
	testOversight := store.TaskOversight{
		Status: store.OversightStatusReady,
		Phases: []store.OversightPhase{{Title: "Test", Summary: "test summary"}},
	}
	if err := h.store.SaveOversight(task.ID, implOversight); err != nil {
		t.Fatalf("save impl oversight: %v", err)
	}
	if err := h.store.SaveTestOversight(task.ID, testOversight); err != nil {
		t.Fatalf("save test oversight: %v", err)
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
