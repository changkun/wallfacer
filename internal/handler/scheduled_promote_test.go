// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// TestScheduledTaskPromotedOnTime verifies that a backlog task with a
// ScheduledAt in the future is NOT promoted immediately, but IS promoted
// after its due time by a timer.
func TestScheduledTaskPromotedOnTime(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithEnv(t)
	h.autoimplement.Store(true)

	ctx := t.Context()

	// Create a backlog task scheduled 200ms from now.
	task, err := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "scheduled soon", Timeout: 15})
	if err != nil {
		t.Fatal(err)
	}
	due := time.Now().Add(200 * time.Millisecond)
	if err := h.currentStore().EditTask(ctx, task.ID, store.TaskEdit{Schedule: &store.Schedule{At: &due}}); err != nil {
		t.Fatalf("EditTask: %v", err)
	}

	// First call: task is not yet due, should stay in backlog.
	// This also arms the precise timer.
	h.tryAutoPromote(ctx)

	got, err := h.currentStore().GetTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != store.TaskStatusBacklog {
		t.Fatalf("expected task to remain in backlog before due time, got %s", got.Status)
	}

	// Poll until the timer fires and promotes the task out of backlog.
	waittest.For(t, testwait.Limit, func() bool {
		got, err := h.currentStore().GetTask(ctx, task.ID)
		return err == nil && got.Status != store.TaskStatusBacklog
	})
}

// TestScheduledTaskTimerCancelsOnContextDone verifies that cancelling the
// context prevents the timer from promoting a scheduled task.
func TestScheduledTaskTimerCancelsOnContextDone(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithEnv(t)
	h.autoimplement.Store(true)

	ctx, cancel := context.WithCancel(context.Background())

	// Create a backlog task scheduled 200ms from now.
	task, err := h.currentStore().CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "cancel test", Timeout: 15})
	if err != nil {
		t.Fatal(err)
	}
	due := time.Now().Add(200 * time.Millisecond)
	if err := h.currentStore().EditTask(ctx, task.ID, store.TaskEdit{Schedule: &store.Schedule{At: &due}}); err != nil {
		t.Fatalf("EditTask: %v", err)
	}

	// Arm the timer.
	h.tryAutoPromote(ctx)

	// Cancel the context and stop the timer manually (as StartAutoPromoter would).
	cancel()
	h.stopScheduledPromote()

	// Wait past the due time.
	time.Sleep(350 * time.Millisecond)

	// Task must still be in backlog because the timer was stopped.
	got, err := h.currentStore().GetTask(context.Background(), task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != store.TaskStatusBacklog {
		t.Errorf("expected task to remain in backlog after timer cancellation, got %s", got.Status)
	}
}

// A task that is due sooner than the one a timer waits for has it wait for the
// sooner one.
func TestScheduledTask_SoonerOneReplacesTheTimer(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	s := h.currentStore()
	h.SetAutoimplement(true)
	t.Cleanup(h.stopScheduledPromote)
	schedule := func(in time.Duration) uuid.UUID {
		t.Helper()
		task, err := s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "p", Timeout: 15})
		if err != nil {
			t.Fatal(err)
		}
		due := time.Now().Add(in)
		if err := s.EditTask(t.Context(), task.ID, store.TaskEdit{Schedule: &store.Schedule{At: &due}}); err != nil {
			t.Fatal(err)
		}
		h.tryAutoPromote(t.Context())
		return task.ID
	}
	later := schedule(time.Hour)
	sooner := schedule(50 * time.Millisecond)

	waittest.For(t, testwait.Limit, func() bool {
		task, err := s.GetTask(t.Context(), sooner)
		return err == nil && task.Status != store.TaskStatusBacklog
	})
	if task, err := s.GetTask(t.Context(), later); err != nil || task.Status != store.TaskStatusBacklog {
		t.Errorf("the later task: %v, %v, want it in the backlog", task, err)
	}
}
