// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
)

// onSchedule runs a test with the clock of a bubble, in which a slow computer makes nothing due.
func onSchedule(t *testing.T, test func(t *testing.T, h *scheduled)) {
	t.Helper()
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		h := &scheduled{newTestHandler(t)}
		h.autoimplement.Store(true)
		t.Cleanup(h.stopScheduledPromote)
		test(t, h)
	})
}

type scheduled struct{ *Board }

// add makes a task that starts at a time from now, and has the automation look at it.
func (h *scheduled) add(t *testing.T, in time.Duration) uuid.UUID {
	t.Helper()
	task, err := h.store.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "p"})
	if err != nil {
		t.Fatal(err)
	}
	due := time.Now().Add(in)
	if err := h.store.EditTask(t.Context(), task.ID, store.TaskEdit{Schedule: &store.Schedule{At: &due}}); err != nil {
		t.Fatal(err)
	}
	h.tryAutoPromote(t.Context())
	return task.ID
}

// waits reports whether a task is still in the backlog when nothing goes on any more.
func (h *scheduled) waits(t *testing.T, id uuid.UUID) bool {
	t.Helper()
	synctest.Wait()
	task, err := h.store.GetTask(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return task.Status == store.TaskStatusBacklog
}

// A task starts at its time, and not at the next look of the automation after it.
func TestScheduledTask_StartsOnTime(t *testing.T) {
	onSchedule(t, func(t *testing.T, h *scheduled) {
		task := h.add(t, time.Hour)
		time.Sleep(time.Hour - time.Second)
		if !h.waits(t, task) {
			t.Error("the task has started before its time")
		}
		time.Sleep(time.Second)
		if h.waits(t, task) {
			t.Error("the task has not started at its time")
		}
	})
}

// Nothing starts any more once the automation is stopped.
func TestScheduledTask_StaysWhenTheAutomationStops(t *testing.T) {
	onSchedule(t, func(t *testing.T, h *scheduled) {
		ctx, stop := context.WithCancel(t.Context())
		h.StartAutoPromoter(ctx)
		task := h.add(t, time.Hour)
		stop()
		time.Sleep(2 * time.Hour)
		if !h.waits(t, task) {
			t.Error("the task has started")
		}
	})
}

// A task that is due sooner than the one a timer waits for has it wait for the
// sooner one.
func TestScheduledTask_SoonerOneReplacesTheTimer(t *testing.T) {
	onSchedule(t, func(t *testing.T, h *scheduled) {
		later, sooner := h.add(t, 2*time.Hour), h.add(t, time.Hour)
		time.Sleep(time.Hour)
		if h.waits(t, sooner) || !h.waits(t, later) {
			t.Error("the later task has started, or the sooner one has not")
		}
	})
}
