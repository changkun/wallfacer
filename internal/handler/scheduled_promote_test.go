// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"testing"
	"time"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// TestScheduledTaskPromotedOnTime verifies that a backlog task with a
// ScheduledAt in the future is NOT promoted immediately, but IS promoted
// after its due time via the precise timer set by ensureScheduledPromoteTrigger.
func TestScheduledTaskPromotedOnTime(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithEnv(t)
	h.autoimplement.Store(true)

	ctx := t.Context()

	// Create a backlog task scheduled 200ms from now.
	task, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "scheduled soon", Timeout: 15})
	if err != nil {
		t.Fatal(err)
	}
	due := time.Now().Add(200 * time.Millisecond)
	if err := h.store.EditTask(ctx, task.ID, store.TaskEdit{Schedule: &store.Schedule{At: &due}}); err != nil {
		t.Fatalf("EditTask: %v", err)
	}

	// First call: task is not yet due, should stay in backlog.
	// This also arms the precise timer.
	h.tryAutoPromote(ctx)

	got, err := h.store.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != store.TaskStatusBacklog {
		t.Fatalf("expected task to remain in backlog before due time, got %s", got.Status)
	}

	// Poll until the timer fires and promotes the task out of backlog.
	waittest.For(t, testwait.Limit, func() bool {
		got, err := h.store.GetTask(ctx, task.ID)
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
	task, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "cancel test", Timeout: 15})
	if err != nil {
		t.Fatal(err)
	}
	due := time.Now().Add(200 * time.Millisecond)
	if err := h.store.EditTask(ctx, task.ID, store.TaskEdit{Schedule: &store.Schedule{At: &due}}); err != nil {
		t.Fatalf("EditTask: %v", err)
	}

	// Arm the timer.
	h.tryAutoPromote(ctx)

	// Cancel the context and stop the timer manually (as StartAutoPromoter would).
	cancel()
	h.scheduledPromoteMu.Lock()
	if h.scheduledPromoteTimer != nil {
		h.scheduledPromoteTimer.Stop()
		h.scheduledPromoteTimer = nil
	}
	h.scheduledPromoteMu.Unlock()

	// Wait past the due time.
	time.Sleep(350 * time.Millisecond)

	// Task must still be in backlog because the timer was stopped.
	got, err := h.store.GetTask(context.Background(), task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != store.TaskStatusBacklog {
		t.Errorf("expected task to remain in backlog after timer cancellation, got %s", got.Status)
	}
}

// TestEnsureScheduledPromoteTrigger_AlreadyDue verifies that
// ensureScheduledPromoteTrigger is a no-op when the due time is in the past,
// leaving any existing timer untouched.
func TestEnsureScheduledPromoteTrigger_AlreadyDue(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithEnv(t)
	ctx := context.Background()

	// Past due time should not set a timer.
	h.ensureScheduledPromoteTrigger(ctx, time.Now().Add(-1*time.Second))

	h.scheduledPromoteMu.Lock()
	timerSet := h.scheduledPromoteTimer != nil
	h.scheduledPromoteMu.Unlock()

	if timerSet {
		t.Error("expected no timer to be set for a past due time")
	}
}

// TestEnsureScheduledPromoteTrigger_ReplacesLaterTimer verifies that setting a
// sooner due time replaces an existing timer with a later deadline.
func TestEnsureScheduledPromoteTrigger_ReplacesLaterTimer(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithEnv(t)
	ctx := context.Background()

	// Arm a timer 10 seconds out.
	h.ensureScheduledPromoteTrigger(ctx, time.Now().Add(10*time.Second))
	h.scheduledPromoteMu.Lock()
	first := h.scheduledPromoteTimer
	h.scheduledPromoteMu.Unlock()
	if first == nil {
		t.Fatal("expected timer to be set")
	}

	// Replace with a sooner timer (500ms).
	h.ensureScheduledPromoteTrigger(ctx, time.Now().Add(500*time.Millisecond))
	h.scheduledPromoteMu.Lock()
	second := h.scheduledPromoteTimer
	h.scheduledPromoteMu.Unlock()

	if second == nil {
		t.Fatal("expected replacement timer to be set")
	}
	if second == first {
		t.Error("expected a new timer instance after replacement")
	}

	// Clean up.
	h.scheduledPromoteMu.Lock()
	if h.scheduledPromoteTimer != nil {
		h.scheduledPromoteTimer.Stop()
	}
	h.scheduledPromoteMu.Unlock()
}
