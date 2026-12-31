// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/store"
)

// FailTaskMoveAfter is a place in the backlog after a task that is no longer there.
var FailTaskMoveAfter = failure.New(failure.Conflict, "task_move_after_gone",
	"The task before it is no longer in the backlog. Choose another place.")

// MoveRefusal is why a task did not get its place, and nil when it did.
func MoveRefusal(err error) *Refusal {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, store.ErrMoveTask):
		return &Refusal{Failure: failTaskNotInBacklog}
	case errors.Is(err, store.ErrMoveAfter):
		return &Refusal{Failure: FailTaskMoveAfter}
	default:
		return TeamRefusal(err, FailTaskNotSaved)
	}
}

// PlaceTask gives a task its place. That of one on the board of a team is the same for all.
func (b *Board) PlaceTask(ctx context.Context, id uuid.UUID, after *store.Task) error {
	t, err := b.Store.GetTask(ctx, id)
	if err != nil {
		return err
	}
	if d := b.Desk(); d != nil && t.IsOn(d.Board()) {
		// Of what is here, this computer knows before the board does that work on it has begun.
		if t.Status != store.TaskStatusBacklog {
			return store.ErrMoveTask
		}
		if after != nil && (!after.IsOn(d.Board()) || after.Status != store.TaskStatusBacklog) {
			return store.ErrMoveAfter
		}
		if err := d.Move(ctx, t, after); err != nil {
			return err
		}
		b.SyncTeam(context.WithoutCancel(ctx), d, true)
		return nil
	}
	if after == nil {
		return b.Store.MoveTask(ctx, id, nil)
	}
	return b.Store.MoveTask(ctx, id, &after.ID)
}
