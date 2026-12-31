// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"log/slog"
	"sync"
	"testing"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// logCaptureHandler is a minimal slog.Handler that records every log record
// in memory so tests can assert on structured log output without writing to
// stdout. All methods are thread-safe via mu.
type logCaptureHandler struct {
	mu      sync.Mutex
	records []slog.Record
}

func (h *logCaptureHandler) Enabled(_ context.Context, _ slog.Level) bool { return true }

func (h *logCaptureHandler) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.records = append(h.records, r.Clone())
	return nil
}

func (h *logCaptureHandler) WithAttrs(_ []slog.Attr) slog.Handler { return h }
func (h *logCaptureHandler) WithGroup(_ string) slog.Handler      { return h }

func (h *logCaptureHandler) hasError(msg string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, r := range h.records {
		if r.Level == slog.LevelError && r.Message == msg {
			return true
		}
	}
	return false
}

// TestInsertEventOrLog_ErrorNoPanic verifies that InsertEventOrLog does not
// panic when InsertEvent returns an error (task deleted between status update
// and event write), increments the autoimplement error counter, and emits a
// structured ERROR log record.
func TestInsertEventOrLog_ErrorNoPanic(t *testing.T) {
	b, reg := newTestHandlerWithRegistry(t)
	ctx := context.Background()

	// Create a task so we have a valid ID, then delete it to force
	// InsertEvent to return "task not found".
	task, err := b.Store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "probe", Kind: store.TaskKindTask})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err := b.Store.DeleteTask(ctx, task.ID, "test teardown"); err != nil {
		t.Fatalf("DeleteTask: %v", err)
	}

	// Redirect logger.Core to our in-memory capture so we can assert on
	// the logged record without touching stdout.
	capture := &logCaptureHandler{}
	orig := logger.Core
	logger.Core = slog.New(capture).With("component", "handler")
	t.Cleanup(func() { logger.Core = orig })

	// Must not panic.
	b.InsertEventOrLog(ctx, b.Store, task.ID, store.EventTypeSystem, map[string]string{"msg": "probe"})

	// (b) The error counter must have been incremented.
	got := autoimplementCounterValue(t, reg, "event_write", "error")
	if got != 1 {
		t.Errorf("expected event_write/error counter = 1, got %v", got)
	}

	// (c) A structured ERROR log line must have been emitted.
	if !capture.hasError("InsertEvent failed") {
		t.Error("expected an ERROR log record with message \"InsertEvent failed\" but none found")
	}
}

// TestInsertEventOrLog_SuccessNoCounter verifies that InsertEventOrLog does
// NOT increment the error counter when InsertEvent succeeds.
func TestInsertEventOrLog_SuccessNoCounter(t *testing.T) {
	t.Parallel()
	b, reg := newTestHandlerWithRegistry(t)
	ctx := context.Background()

	task, err := b.Store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "probe", Kind: store.TaskKindTask})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	b.InsertEventOrLog(ctx, b.Store, task.ID, store.EventTypeSystem, map[string]string{"msg": "ok"})

	got := autoimplementCounterValue(t, reg, "event_write", "error")
	if got != 0 {
		t.Errorf("expected event_write/error counter = 0, got %v", got)
	}
}
