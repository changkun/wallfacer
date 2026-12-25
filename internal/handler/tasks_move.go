// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"net/http"

	"github.com/google/uuid"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/store"
)

var (
	failTaskMove = newFailure(http.StatusConflict, "task_not_in_backlog",
		"Only a task in the backlog can be moved. This one has left it.")
	failTaskMoveAfter = newFailure(http.StatusConflict, "task_move_after_gone",
		"The task it should follow is not in the backlog any more. Choose another place.")
)

// MoveTask answers POST /api/tasks/{id}/move: it puts a backlog task right after
// another one, or first when after is null.
func (h *Handler) MoveTask(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	req, ok := decodeBody[struct {
		After *uuid.UUID `json:"after"`
	}](w, r)
	if !ok {
		return
	}
	s, ok := h.requireStore(w, r)
	if !ok {
		return
	}
	if _, ok := s.FindTask(r.Context(), principalFromRequest(r), id); !ok {
		fail(w, r, failTaskNotFound, nil)
		return
	}
	if req.After != nil {
		if _, ok := s.FindTask(r.Context(), principalFromRequest(r), *req.After); !ok {
			fail(w, r, failTaskMoveAfter, nil)
			return
		}
	}
	switch err := s.MoveTask(r.Context(), id, req.After); {
	case errors.Is(err, store.ErrMoveTask):
		fail(w, r, failTaskMove, nil)
		return
	case errors.Is(err, store.ErrMoveAfter):
		fail(w, r, failTaskMoveAfter, nil)
		return
	case err != nil:
		fail(w, r, failTaskNotSaved, err)
		return
	}
	moved, err := s.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, failTaskNotFound, nil)
		return
	}
	httpjson.Write(w, http.StatusOK, moved)
}
