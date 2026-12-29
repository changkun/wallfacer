// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/store"
)

var failTaskMoveAfter = newFailure(http.StatusConflict, "task_move_after_gone",
	"The task before it is no longer in the backlog. Choose another place.")

// MoveTask answers POST …/tasks/{id}/move: it puts a backlog task right after
// another one, or first when after is null.
func (b *Board) MoveTask(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	req, ok := decodeBody[struct {
		After *uuid.UUID `json:"after"`
	}](w, r)
	if !ok {
		return
	}
	s := b.store
	var after *store.Task
	if req.After != nil {
		found, ok := s.FindTask(r.Context(), principalFromRequest(r), *req.After)
		if !ok {
			fail(w, r, failTaskMoveAfter, nil)
			return
		}
		after = &found.Task
	}
	switch err := b.move(r.Context(), id, after); {
	case errors.Is(err, store.ErrMoveTask):
		fail(w, r, failTaskNotInBacklog, nil)
		return
	case errors.Is(err, store.ErrMoveAfter):
		fail(w, r, failTaskMoveAfter, nil)
		return
	case err != nil:
		failTeam(w, r, err, failTaskNotSaved)
		return
	}
	moved, err := s.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, failTaskNotFound, nil)
		return
	}
	reply.JSON(w, http.StatusOK, moved)
}

// move gives a task its place. That of one on the board of a team is the same for all.
func (b *Board) move(ctx context.Context, id uuid.UUID, after *store.Task) error {
	t, err := b.store.GetTask(ctx, id)
	if err != nil {
		return err
	}
	if d := b.desk.Load(); d != nil && t.IsOn(d.Board()) {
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
		b.syncTeam(context.WithoutCancel(ctx), d, true)
		return nil
	}
	if after == nil {
		return b.store.MoveTask(ctx, id, nil)
	}
	return b.store.MoveTask(ctx, id, &after.ID)
}
