// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package work

import (
	"cmp"
	"context"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
)

// Start has an agent begin with a task of the backlog, if one more may work. Otherwise a task
// that a person starts is queued, and the automation begins with it when there is room. when is
// a condition for whoever has found the task a while ago, or nil.
func (w *Work) Start(ctx context.Context, id uuid.UUID, by store.Trigger, when func(*store.Task) bool) error {
	return w.alone(func(h held) error { return h.start(ctx, id, by, when) })
}

func (h held) start(ctx context.Context, id uuid.UUID, by store.Trigger, when func(*store.Task) bool) error {
	task, err := h.task(ctx, id)
	if err != nil {
		return err
	}
	if task.Status != store.TaskStatusBacklog {
		return &StatusError{task.Status}
	}
	if err := h.room(by); err != nil {
		if by == store.TriggerUser {
			return h.queue(ctx, task)
		}
		return err
	}
	if when != nil && !when(task) {
		return ErrChanged
	}
	if task.Shared != nil && by == store.TriggerUser { // who starts it has read what it says
		if err := h.w.ws.Tasks.TextSeen(ctx, id); err != nil {
			return err
		}
	}
	if err := h.w.ws.Tasks.UpdateTaskStatus(ctx, id, store.TaskStatusInProgress); err != nil {
		return err
	}
	if by == store.TriggerAutoPromote { // which only waited for room, or for what comes before the task
		if by = cmp.Or(task.StartsWhenReady, by); task.QueuedAt != nil {
			by = store.TriggerUser
		}
	}
	h.moved(ctx, task, store.TaskStatusInProgress, by)
	h.w.server.agents.RunBackground(id)
	return nil
}

// queue has a task start when there is room. One that is queued already keeps its place.
func (h held) queue(ctx context.Context, task *store.Task) error {
	if task.Shared != nil { // who starts it has read what it says
		if err := h.w.ws.Tasks.TextSeen(ctx, task.ID); err != nil {
			return err
		}
	}
	if task.QueuedAt != nil {
		return nil
	}
	if err := h.w.ws.Tasks.SetQueued(ctx, task.ID, true); err != nil {
		return err
	}
	h.says(ctx, task.ID, "Queued. Starts when another task ends.")
	return nil
}

// Unqueue has a task stay in the backlog that was started while there was no room, or while it
// had to wait for others.
func (w *Work) Unqueue(ctx context.Context, id uuid.UUID) error {
	return w.alone(func(h held) error {
		task, err := h.task(ctx, id)
		switch {
		case err != nil:
			return err
		case task.Status != store.TaskStatusBacklog:
			return &StatusError{task.Status}
		case task.QueuedAt == nil && task.StartsWhenReady == "":
			return nil
		}
		if err := h.w.ws.Tasks.SetQueued(ctx, id, false); err != nil {
			return err
		}
		h.says(ctx, id, "Removed from the queue.")
		return nil
	})
}
