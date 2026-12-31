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

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
)

// --- GetOversight ---

func TestGetOversight_PendingWhenNoFile(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.Store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test"})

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
	task, _ := h.Store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test"})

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
	task, _ := h.Store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test"})

	implOversight := store.TaskOversight{
		Status: store.OversightStatusReady,
		Phases: []store.OversightPhase{{Title: "Impl", Summary: "impl summary"}},
	}
	if err := h.Store.SaveOversight(task.ID, implOversight); err != nil {
		t.Fatalf("save impl oversight: %v", err)
	}
	saved := `{"status":"ready","phases":[{"title":"Test","summary":"test summary"}]}`
	if err := os.WriteFile(filepath.Join(h.Store.DataDir(), task.ID.String(), "oversight-test.json"), []byte(saved), 0o600); err != nil {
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
