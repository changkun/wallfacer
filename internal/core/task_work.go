// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

// openTasks returns the tasks of the open workspaces.
func (a *App) openTasks() []*store.Store {
	opened := a.Workspaces.Opened()
	tasks := make([]*store.Store, len(opened))
	for i, open := range opened {
		tasks[i] = open.Store
	}
	return tasks
}

// workOfBoard is what changes the tasks of the board, for people and for the automation.
func (b *Board) workOfBoard() *work.Work {
	return b.workServer.In(work.Workspace{
		Tasks: b.Store,
		Most:  b.maxConcurrentTasks,
		Record: func(ctx context.Context, id uuid.UUID, kind store.EventType, data any) {
			b.InsertEventOrLog(ctx, b.Store, id, kind, data)
		},
		Moved: b.moved,
	})
}

// moved keeps in step with a task what the board has of it besides. The chats about it are put
// away when its agent begins or it is given up. They come back with it to the backlog, where
// its prompt can be changed again, and when it goes on with a message.
func (b *Board) moved(before *store.Task, to store.TaskStatus, by store.Trigger) {
	b.forgetChanges(before)
	switch id := before.ID.String(); {
	case to == store.TaskStatusBacklog, by == store.TriggerFeedback:
		b.cascadeUnarchiveThreadsForTask(id)
	case to == store.TaskStatusCancelled, to == work.Nowhere, before.Status == store.TaskStatusBacklog:
		b.cascadeArchiveThreadsForTask(id)
	}
}

// forgetChanges has git asked again what a task has changed.
func (b *Board) forgetChanges(t *store.Task) { b.diffCache.invalidate(t.ID) }

// WorkRefusal tells the person why a task was not changed, and is nil when it was. status is
// the failure for a task whose status does not allow the change.
func WorkRefusal(err error, status failure.Failure) *Refusal {
	if _, ok := errors.AsType[*work.StatusError](err); ok || errors.Is(err, store.ErrNotWaiting) {
		return &Refusal{Failure: status}
	}
	switch {
	case err == nil:
		return nil
	case errors.Is(err, store.ErrTaskNotFound):
		return &Refusal{Failure: FailTaskNotFound}
	case errors.Is(err, store.ErrTaskClosed):
		return &Refusal{Failure: failTaskReadsNothing}
	case errors.Is(err, work.ErrPartsOpen):
		return &Refusal{Failure: failTaskPartsOpen}
	case errors.Is(err, work.ErrChanged):
		return &Refusal{Failure: failTaskChanged}
	default:
		return &Refusal{Failure: FailTaskNotSaved, Cause: err}
	}
}
