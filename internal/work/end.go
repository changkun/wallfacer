// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package work

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
)

// Cancel gives a task up with its parts, and returns it as it was. Its working copies are gone
// when this returns.
func (w *Work) Cancel(ctx context.Context, id uuid.UUID) (before *store.Task, err error) {
	var parts []store.Task
	err = w.alone(func(h held) error {
		before, parts, err = h.cancel(ctx, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return before, w.empty(before, parts, nil)
}

func (h held) cancel(ctx context.Context, id uuid.UUID) (task *store.Task, parts []store.Task, err error) {
	if task, err = h.task(ctx, id); err != nil {
		return nil, nil, err
	}
	switch task.Status {
	case store.TaskStatusBacklog, store.TaskStatusInProgress, store.TaskStatusWaiting, store.TaskStatusFailed:
	default: // it is over, or its work is on its way
		return nil, nil, &StatusError{task.Status}
	}
	parts = h.w.ws.Tasks.PartsOf(ctx, id)
	// This comes first, because a run that is between two turns has no agent to stop, and
	// looks at the status before it starts the next.
	if err := h.w.ws.Tasks.CancelTask(ctx, id); err != nil {
		return nil, nil, err
	}
	h.w.server.agents.StopAgents(id)
	h.left(ctx, task, store.TaskStatusCancelled, store.TriggerUser)
	h.empties(task)
	h.partsEnd(parts)
	return task, parts, nil
}

// Stop ends the turn of a task and those of its parts, and has it wait for its person. A part is
// cancelled: whether its work goes on is for its lead to decide, which is told so.
func (w *Work) Stop(ctx context.Context, id uuid.UUID) error {
	task, err := w.ws.Tasks.GetTask(ctx, id)
	if err != nil {
		return err
	}
	if task.IsPart() {
		_, err := w.Cancel(ctx, id)
		return err
	}
	return w.alone(func(h held) error {
		if err := h.w.ws.Tasks.StopTurn(ctx, id); err != nil {
			return err
		}
		h.w.server.agents.StopAgents(id)
		h.partsEnd(h.w.ws.Tasks.PartsOf(ctx, id))
		return nil
	})
}

// partsEnd ends the agents of the parts of a task that goes no further with them.
func (h held) partsEnd(parts []store.Task) {
	for _, part := range parts {
		if part.Status == store.TaskStatusInProgress {
			h.w.server.agents.StopAgents(part.ID)
		}
	}
}

// Discard puts a task into the trash with its parts. Its working copies do not go there, and are
// gone when this returns.
func (w *Work) Discard(ctx context.Context, id uuid.UUID, reason string) error {
	var task *store.Task
	var parts []store.Task
	err := w.alone(func(h held) (err error) {
		task, parts, err = h.discard(ctx, id, reason)
		return err
	})
	if err != nil {
		return err
	}
	return w.empty(task, parts, nil)
}

func (h held) discard(ctx context.Context, id uuid.UUID, reason string) (task *store.Task, parts []store.Task, err error) {
	if task, err = h.task(ctx, id); err != nil {
		return nil, nil, err
	}
	parts = h.w.ws.Tasks.PartsOf(ctx, id)
	works := func(t store.Task) bool { return t.Status == store.TaskStatusInProgress }
	switch {
	case task.Status == store.TaskStatusCommitting: // its working copies are in use
		return nil, nil, &StatusError{task.Status}
	case works(*task) || slices.ContainsFunc(parts, works):
		// Nothing works on it when it comes back from the trash.
		if err := h.w.ws.Tasks.CancelTask(ctx, id); err != nil {
			return nil, nil, err
		}
		h.left(ctx, task, store.TaskStatusCancelled, store.TriggerUser)
		defer h.partsEnd(parts)
		defer h.w.server.agents.StopAgents(id) // also when it does not get into the trash after that
	}
	if err := h.w.ws.Tasks.DeleteTask(ctx, id, reason); err != nil {
		return nil, nil, err
	}
	h.w.ws.Moved(task, Nowhere, store.TriggerUser)
	h.empties(task)
	return task, parts, nil
}

// empties announces that a task loses its working copies. Nobody changes it until [Work.empty]
// has removed them: its agent would begin in one that goes away.
func (h held) empties(task *store.Task) { h.w.server.emptied[task.ID] = true }

// empty removes the working copies of a task and of its parts, which are over, and does then,
// unless it is nil, before anybody else can change the task. It can wait for an agent, and only
// this task waits with it.
func (w *Work) empty(task *store.Task, parts []store.Task, then func(held) error) error {
	for _, t := range append(parts, *task) {
		if len(t.WorktreePaths) > 0 {
			w.server.agents.CleanupWorktrees(t.ID, t.WorktreePaths, t.BranchName)
		}
	}
	return w.alone(func(h held) error {
		delete(h.w.server.emptied, task.ID)
		if then == nil {
			return nil
		}
		return then(h)
	})
}
