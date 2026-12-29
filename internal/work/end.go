// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package work

import (
	"context"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
)

// Cancel gives a task up, and returns it as it was. Its working copies are gone when this
// returns.
func (w *Work) Cancel(ctx context.Context, id uuid.UUID) (before *store.Task, err error) {
	err = w.alone(func(h held) error {
		before, err = h.cancel(ctx, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	w.cleanUp(before)
	return before, nil
}

func (h held) cancel(ctx context.Context, id uuid.UUID) (*store.Task, error) {
	task, err := h.task(ctx, id)
	if err != nil {
		return nil, err
	}
	switch task.Status {
	case store.TaskStatusBacklog, store.TaskStatusInProgress, store.TaskStatusWaiting, store.TaskStatusFailed:
	default: // it is over, or its work is on its way
		return nil, &StatusError{task.Status}
	}
	// This comes first, because a run that is between two turns has no agent to stop, and
	// looks at the status before it starts the next.
	if err := h.w.ws.Tasks.CancelTask(ctx, id); err != nil {
		return nil, err
	}
	h.w.server.agents.StopAgents(id)
	h.left(ctx, task, store.TaskStatusCancelled, store.TriggerUser)
	return task, nil
}

// Discard puts a task into the trash. Its working copies do not go there, and are gone when this
// returns.
func (w *Work) Discard(ctx context.Context, id uuid.UUID, reason string) error {
	var task *store.Task
	err := w.alone(func(h held) (err error) {
		task, err = h.discard(ctx, id, reason)
		return err
	})
	if err != nil {
		return err
	}
	w.cleanUp(task)
	return nil
}

func (h held) discard(ctx context.Context, id uuid.UUID, reason string) (*store.Task, error) {
	task, err := h.task(ctx, id)
	if err != nil {
		return nil, err
	}
	switch task.Status {
	case store.TaskStatusCommitting: // its working copies are in use
		return nil, &StatusError{task.Status}
	case store.TaskStatusInProgress:
		// Nothing works on it when it comes back from the trash.
		if err := h.w.ws.Tasks.CancelTask(ctx, id); err != nil {
			return nil, err
		}
		h.moved(ctx, task, store.TaskStatusCancelled, store.TriggerUser)
		defer h.w.server.agents.StopAgents(id) // also when it does not get into the trash after that
	}
	if err := h.w.ws.Tasks.DeleteTask(ctx, id, reason); err != nil {
		return nil, err
	}
	h.w.ws.Moved(task, Nowhere, store.TriggerUser)
	return task, nil
}

// cleanUp removes the working copies of a task that is over. It can wait for an agent, so
// nothing else waits for it.
func (w *Work) cleanUp(task *store.Task) {
	if len(task.WorktreePaths) > 0 {
		w.server.agents.CleanupWorktrees(task.ID, task.WorktreePaths, task.BranchName)
	}
}
