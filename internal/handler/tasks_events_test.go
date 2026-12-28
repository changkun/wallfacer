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

// --- GetTurnUsage tests ---

func TestGetTurnUsage_NoRecords(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()

	task, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test", Kind: store.TaskKindTask})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/turn-usage", nil)
	w := httptest.NewRecorder()
	h.GetTurnUsage(w, req, task.ID)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var records []store.TurnUsageRecord
	if err := json.UnmarshalRead(w.Body, &records, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(records) != 0 {
		t.Errorf("expected 0 records, got %d", len(records))
	}
}

func TestGetTurnUsage_WithRecords(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()

	task, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test", Kind: store.TaskKindTask})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	rec := store.TurnUsageRecord{
		Turn:         1,
		Timestamp:    time.Now().UTC(),
		InputTokens:  100,
		OutputTokens: 50,
		CostUSD:      0.01,
		StopReason:   "end_turn",
	}
	if err := h.store.AppendTurnUsage(task.ID, rec); err != nil {
		t.Fatalf("AppendTurnUsage: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/turn-usage", nil)
	w := httptest.NewRecorder()
	h.GetTurnUsage(w, req, task.ID)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var records []store.TurnUsageRecord
	if err := json.UnmarshalRead(w.Body, &records, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(records))
	}
	if records[0].InputTokens != 100 {
		t.Errorf("expected 100 input tokens, got %d", records[0].InputTokens)
	}
}
