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

// spansEnvelope mirrors the {"spans": [...]} response shape.
type spansEnvelope struct {
	Spans []store.SpanResult `json:"spans"`
}

// --- GetTaskSpans HTTP handler tests ---

func TestGetTaskSpans_EmptyWhenNoSpanEvents(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test"})

	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/spans", nil)
	w := httptest.NewRecorder()
	h.GetTaskSpans(w, req, task.ID)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var env spansEnvelope
	if err := json.UnmarshalRead(w.Body, &env, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(env.Spans) != 0 {
		t.Errorf("expected 0 spans, got %d", len(env.Spans))
	}
}

func TestGetTaskSpans_MultipleSpansSortedByStartTime(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test"})

	// Insert spans for two turns in chronological order.
	_ = h.store.InsertEvent(ctx, task.ID, store.EventTypeSpanStart, store.SpanData{Phase: "worktree_setup", Label: "worktree_setup"})

	_ = h.store.InsertEvent(ctx, task.ID, store.EventTypeSpanEnd, store.SpanData{Phase: "worktree_setup", Label: "worktree_setup"})

	_ = h.store.InsertEvent(ctx, task.ID, store.EventTypeSpanStart, store.SpanData{Phase: "agent_turn", Label: "agent_turn_1"})

	_ = h.store.InsertEvent(ctx, task.ID, store.EventTypeSpanEnd, store.SpanData{Phase: "agent_turn", Label: "agent_turn_1"})

	_ = h.store.InsertEvent(ctx, task.ID, store.EventTypeSpanStart, store.SpanData{Phase: "agent_turn", Label: "agent_turn_2"})

	_ = h.store.InsertEvent(ctx, task.ID, store.EventTypeSpanEnd, store.SpanData{Phase: "agent_turn", Label: "agent_turn_2"})

	_ = h.store.InsertEvent(ctx, task.ID, store.EventTypeSpanStart, store.SpanData{Phase: "commit", Label: "commit"})

	_ = h.store.InsertEvent(ctx, task.ID, store.EventTypeSpanEnd, store.SpanData{Phase: "commit", Label: "commit"})

	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/spans", nil)
	w := httptest.NewRecorder()
	h.GetTaskSpans(w, req, task.ID)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var env spansEnvelope
	if err := json.UnmarshalRead(w.Body, &env, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(env.Spans) != 4 {
		t.Fatalf("expected 4 spans, got %d", len(env.Spans))
	}

	// Verify ordering by started_at (ascending).
	for i := 1; i < len(env.Spans); i++ {
		if env.Spans[i].StartedAt.Before(env.Spans[i-1].StartedAt) {
			t.Errorf("span %d started before span %d: %v < %v",
				i, i-1, env.Spans[i].StartedAt, env.Spans[i-1].StartedAt)
		}
	}

	// Verify phase and label values.
	expected := []struct{ phase, label string }{
		{"worktree_setup", "worktree_setup"},
		{"agent_turn", "agent_turn_1"},
		{"agent_turn", "agent_turn_2"},
		{"commit", "commit"},
	}
	for i, e := range expected {
		if env.Spans[i].Phase != e.phase {
			t.Errorf("span %d: expected phase %q, got %q", i, e.phase, env.Spans[i].Phase)
		}
		if env.Spans[i].Label != e.label {
			t.Errorf("span %d: expected label %q, got %q", i, e.label, env.Spans[i].Label)
		}
	}
}

func TestGetTaskSpans_DurationMSCorrect(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test"})

	before := time.Now()
	_ = h.store.InsertEvent(ctx, task.ID, store.EventTypeSpanStart, store.SpanData{Phase: "commit", Label: "commit"})

	time.Sleep(10 * time.Millisecond)
	_ = h.store.InsertEvent(ctx, task.ID, store.EventTypeSpanEnd, store.SpanData{Phase: "commit", Label: "commit"})

	after := time.Now()

	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/spans", nil)
	w := httptest.NewRecorder()
	h.GetTaskSpans(w, req, task.ID)

	var env spansEnvelope
	_ = json.UnmarshalRead(w.Body, &env, jsonopt.Read)

	if len(env.Spans) != 1 {
		t.Fatalf("expected 1 span, got %d", len(env.Spans))
	}
	maxExpected := after.Sub(before).Milliseconds() + 5 // small tolerance
	if env.Spans[0].DurationMS < 10 || env.Spans[0].DurationMS > maxExpected {
		t.Errorf("duration_ms %d out of expected range [10, %d]", env.Spans[0].DurationMS, maxExpected)
	}
}

func TestGetTaskSpans_UnclosedSpanIncluded(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test"})

	// Start without end.
	_ = h.store.InsertEvent(ctx, task.ID, store.EventTypeSpanStart, store.SpanData{Phase: "commit", Label: "commit"})

	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/spans", nil)
	w := httptest.NewRecorder()
	h.GetTaskSpans(w, req, task.ID)

	var env spansEnvelope
	_ = json.UnmarshalRead(w.Body, &env, jsonopt.Read)

	if len(env.Spans) != 1 {
		t.Errorf("expected 1 span for unclosed start, got %d", len(env.Spans))
	}
	if len(env.Spans) == 1 {
		if !env.Spans[0].EndedAt.IsZero() {
			t.Errorf("expected zero EndedAt for unclosed span, got %v", env.Spans[0].EndedAt)
		}
		if env.Spans[0].DurationMS != 0 {
			t.Errorf("expected DurationMS=0 for unclosed span, got %d", env.Spans[0].DurationMS)
		}
	}
}

func TestGetTaskSpans_NonSpanEventsIgnored(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test"})

	// Mix span events with non-span events.
	_ = h.store.InsertEvent(ctx, task.ID, store.EventTypeStateChange, map[string]string{"to": "in_progress"})

	_ = h.store.InsertEvent(ctx, task.ID, store.EventTypeSpanStart, store.SpanData{Phase: "agent_turn", Label: "agent_turn_1"})

	_ = h.store.InsertEvent(ctx, task.ID, store.EventTypeOutput, map[string]string{"result": "done"})

	_ = h.store.InsertEvent(ctx, task.ID, store.EventTypeSpanEnd, store.SpanData{Phase: "agent_turn", Label: "agent_turn_1"})

	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/spans", nil)
	w := httptest.NewRecorder()
	h.GetTaskSpans(w, req, task.ID)

	var env spansEnvelope
	_ = json.UnmarshalRead(w.Body, &env, jsonopt.Read)

	if len(env.Spans) != 1 {
		t.Errorf("expected 1 span (non-span events ignored), got %d", len(env.Spans))
	}
	if len(env.Spans) == 1 && env.Spans[0].Phase != "agent_turn" {
		t.Errorf("expected phase 'agent_turn', got %q", env.Spans[0].Phase)
	}
}
