// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package work

import (
	"context"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
)

// Start has an agent begin with a task of the backlog, if one more may work. when is a
// condition for whoever has found the task a while ago, or nil.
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
	if !task.IsTestRun { // a test does not take the place of a task
		if err := h.room(by); err != nil {
			return err
		}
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
	h.moved(ctx, task, store.TaskStatusInProgress, by)
	h.w.server.agents.RunBackground(id)
	return nil
}
