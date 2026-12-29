// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package work

import (
	"cmp"
	"context"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
)

// CanBeginAgain reports whether a task with this status can go back to the backlog.
func CanBeginAgain(status store.TaskStatus) bool {
	switch status {
	case store.TaskStatusDone, store.TaskStatusFailed, store.TaskStatusCancelled, store.TaskStatusWaiting:
		return true
	default:
		return false
	}
}

// BeginAgain puts a task that has run back into the backlog. prompt replaces the one it has,
// unless it is empty. The next run goes on where the last one stopped. With fresh it does not,
// and the working copies are removed with the work in them. That can wait for an agent, and
// nobody else changes the task until it is done: they would have work begin in a working copy
// that goes away.
func (w *Work) BeginAgain(ctx context.Context, id uuid.UUID, prompt string, fresh bool) error {
	var full *store.Task // the task while it has working copies to remove
	err := w.alone(func(h held) error {
		task, err := h.hasRun(ctx, id)
		if err != nil {
			return err
		}
		if fresh && len(task.WorktreePaths) > 0 {
			full, h.w.server.emptied[id] = task, true
			return nil
		}
		return h.beginAgain(ctx, task, prompt, fresh)
	})
	if full == nil {
		return err
	}
	w.cleanUp(full)
	return w.alone(func(h held) error {
		delete(h.w.server.emptied, id)
		task, err := h.hasRun(ctx, id)
		if err != nil {
			return err
		}
		return h.beginAgain(ctx, task, prompt, fresh)
	})
}

// hasRun returns a task that can go back to the backlog.
func (h held) hasRun(ctx context.Context, id uuid.UUID) (*store.Task, error) {
	task, err := h.task(ctx, id)
	if err == nil && !CanBeginAgain(task.Status) {
		err = &StatusError{task.Status}
	}
	return task, err
}

func (h held) beginAgain(ctx context.Context, task *store.Task, prompt string, fresh bool) error {
	if err := h.w.ws.Tasks.ResetTaskForRetry(ctx, task.ID, cmp.Or(prompt, task.Prompt), fresh); err != nil {
		return err
	}
	h.left(ctx, task, store.TaskStatusBacklog, store.TriggerUser)
	return nil
}

// BeginAgainByItself is BeginAgain for a task whose failure can pass, and spends one of its
// retries, see [store.Store.AutoRetryTask].
func (w *Work) BeginAgainByItself(ctx context.Context, id uuid.UUID) error {
	return w.alone(func(h held) error {
		task, err := h.task(ctx, id)
		if err != nil {
			return err
		}
		if err := h.w.ws.Tasks.AutoRetryTask(ctx, id); err != nil {
			return err
		}
		h.w.ws.Record(ctx, id, store.EventTypeStateChange, store.NewStateChangeData(task.Status, store.TaskStatusBacklog, store.TriggerAutoRetry,
			map[string]string{"failure_category": string(task.FailureCategory)}))
		h.w.ws.Moved(task, store.TaskStatusBacklog, store.TriggerAutoRetry)
		return nil
	})
}
