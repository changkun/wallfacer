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
// and the working copies are removed first, with the work in them.
func (w *Work) BeginAgain(ctx context.Context, id uuid.UUID, prompt string, fresh bool) error {
	again := func(h held) error { return h.beginAgain(ctx, id, prompt, fresh) }
	if !fresh {
		return w.alone(again)
	}
	var task *store.Task
	var parts []store.Task
	err := w.alone(func(h held) (err error) {
		if task, err = h.hasRun(ctx, id); err != nil {
			return err
		}
		parts = h.w.ws.Tasks.PartsOf(ctx, id)
		if err := h.w.ws.Tasks.DropParts(ctx, id); err != nil {
			return err
		}
		h.partsEnd(parts)
		h.empties(task)
		return nil
	})
	if err != nil {
		return err
	}
	return w.empty(task, parts, again)
}

func (h held) beginAgain(ctx context.Context, id uuid.UUID, prompt string, fresh bool) error {
	task, err := h.hasRun(ctx, id)
	if err != nil {
		return err
	}
	if err := h.w.ws.Tasks.ResetTaskForRetry(ctx, id, cmp.Or(prompt, task.Prompt), fresh); err != nil {
		return err
	}
	h.left(ctx, task, store.TaskStatusBacklog, store.TriggerUser)
	return nil
}

// RunAgain puts a task that has run back into the backlog and has an agent begin with it, as
// [Work.Start] does: without room for one more it is queued.
func (w *Work) RunAgain(ctx context.Context, id uuid.UUID) error {
	return w.alone(func(h held) error {
		if err := h.beginAgain(ctx, id, "", false); err != nil {
			return err
		}
		return h.start(ctx, id, store.TriggerUser, nil)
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
