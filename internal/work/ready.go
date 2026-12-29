// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package work

import (
	"context"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
)

// StartWhenReady is [Work.Start] for who wants the work done, and not at any price now: a task
// that has to wait for others stays in the backlog, and the automation begins with it when they
// have landed. So does one without room for it, whoever starts it.
func (w *Work) StartWhenReady(ctx context.Context, id uuid.UUID, by store.Trigger) error {
	return w.alone(func(h held) error { return h.startWhenReady(ctx, id, by) })
}

func (h held) startWhenReady(ctx context.Context, id uuid.UUID, by store.Trigger) error {
	ready, err := h.w.ws.Tasks.AreDependenciesSatisfied(ctx, id)
	if err != nil {
		return err
	}
	if ready {
		if err := h.start(ctx, id, by, nil); !lacksRoom(err) {
			return err
		}
	}
	task, err := h.task(ctx, id)
	switch {
	case err != nil:
		return err
	case task.Status != store.TaskStatusBacklog:
		return &StatusError{task.Status}
	}
	if err := h.w.ws.Tasks.SetStartsWhenReady(ctx, id, by); err != nil {
		return err
	}
	if ready {
		h.says(ctx, id, "Queued. Starts when another task ends.")
	} else {
		h.says(ctx, id, "Starts when the tasks that block it are merged.")
	}
	return nil
}
