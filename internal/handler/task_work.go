// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

// openTasks returns the tasks of the open workspaces.
func (h *Handler) openTasks() []*store.Store {
	opened := h.workspace.Opened()
	tasks := make([]*store.Store, len(opened))
	for i, open := range opened {
		tasks[i] = open.Store
	}
	return tasks
}

// workOfBoard is what changes the tasks of the board, for people and for the automation.
func (b *Board) workOfBoard() *work.Work {
	return b.Handler.work.In(work.Workspace{
		Tasks: b.store,
		Most:  b.maxConcurrentTasks, MostTests: b.maxTestConcurrentTasks,
		Record: func(ctx context.Context, id uuid.UUID, kind store.EventType, data any) {
			b.insertEventOrLog(ctx, b.store, id, kind, data)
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

// forgetChanges has git asked again what a task has changed and how far it is behind.
func (b *Board) forgetChanges(t *store.Task) {
	b.diffCache.invalidate(t.ID)
	for folder, worktree := range t.WorktreePaths {
		b.commitsBehindCache.invalidate(folder, worktree)
	}
}

// workRefusal tells the person why a task was not changed, and is nil when it was. status is
// the failure for a task whose status does not allow the change.
func workRefusal(err error, status failure) *refusal {
	if full, ok := errors.AsType[*work.NoRoomError](err); ok {
		return &refusal{failure: failParallelLimit, details: map[string]any{"limit": full.Limit}}
	}
	if _, ok := errors.AsType[*work.StatusError](err); ok || errors.Is(err, store.ErrNotWaiting) {
		return &refusal{failure: status}
	}
	switch {
	case err == nil:
		return nil
	case errors.Is(err, store.ErrTaskNotFound):
		return &refusal{failure: failTaskNotFound}
	case errors.Is(err, store.ErrTaskClosed):
		return &refusal{failure: failTaskReadsNothing}
	case errors.Is(err, work.ErrChanged):
		return &refusal{failure: failTaskChanged}
	default:
		return &refusal{failure: failTaskNotSaved, cause: err}
	}
}
