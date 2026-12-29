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
	h.w.agents.StopAgents(id)
	h.moved(ctx, task, store.TaskStatusCancelled, store.TriggerUser)
	return task, nil
}

// cleanUp removes the working copies of a task that is over. It can wait for an agent, so
// nothing else waits for it.
func (w *Work) cleanUp(task *store.Task) {
	if len(task.WorktreePaths) > 0 {
		w.agents.CleanupWorktrees(task.ID, task.WorktreePaths, task.BranchName)
	}
}
