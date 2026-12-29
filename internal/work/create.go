// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package work

import (
	"context"
	"errors"

	"latere.ai/x/wallfacer/internal/store"
)

// Then is what comes after a task is made.
type Then int

const (
	// Wait leaves the task in the backlog.
	Wait Then = iota
	// Start has an agent begin with it, see [Work.Start]. Without room for one more it stays in
	// the backlog, and is queued there when a person makes it.
	Start
	// Run has an agent begin with it at once, however many there are. The task never was in
	// the backlog.
	Run
	// WhenReady has an agent begin with it as soon as it can, see [Work.StartWhenReady].
	WhenReady
	// Accept puts the work that the task was made with into the line.
	Accept
)

// Create makes tasks, all of them or none. Nobody else finds one before it is what it is to be:
// what waits for tasks in the backlog would start one whose work is complete.
//
// The tasks are returned as they are now, also with an error, which then says why one of them is
// still in the backlog.
func (w *Work) Create(ctx context.Context, by store.Trigger, then Then, opts ...store.TaskCreateOptions) (made []store.Task, err error) {
	err = w.alone(func(h held) error {
		made, err = h.w.ws.Tasks.CreateTasks(ctx, opts)
		if err != nil {
			return err
		}
		for i := range made {
			err = errors.Join(err, h.settle(ctx, made[i], by, then))
			now, gone := h.task(ctx, made[i].ID)
			if gone != nil {
				return errors.Join(err, gone)
			}
			made[i] = *now
		}
		return err
	})
	return made, err
}

// settle has a new task go where it is to be.
func (h held) settle(ctx context.Context, task store.Task, by store.Trigger, then Then) error {
	id, isNew := task.ID, task
	isNew.Status = Nowhere
	if then == Run {
		return h.run(ctx, &isNew, by)
	}
	h.moved(ctx, &isNew, store.TaskStatusBacklog, by)
	switch then {
	case Start:
		if err := h.start(ctx, id, by, nil); !lacksRoom(err) {
			return err
		}
	case WhenReady:
		return h.startWhenReady(ctx, id, by)
	case Accept:
		return h.lands(&task, by, h.w.ws.Tasks.AcceptUnstarted(ctx, id, by))
	}
	return nil
}

func (h held) run(ctx context.Context, isNew *store.Task, by store.Trigger) error {
	if err := h.w.ws.Tasks.UpdateTaskStatus(ctx, isNew.ID, store.TaskStatusInProgress); err != nil {
		h.moved(ctx, isNew, store.TaskStatusBacklog, by)
		return err
	}
	h.moved(ctx, isNew, store.TaskStatusInProgress, by)
	h.w.server.agents.RunBackground(isNew.ID)
	return nil
}
