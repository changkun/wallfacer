// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/store"
)

// MoveTask answers POST …/tasks/{id}/move: it puts a backlog task right after
// another one, or first when after is null.
func (b *Board) MoveTask(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	req, ok := decodeBody[struct {
		After *uuid.UUID `json:"after"`
	}](w, r)
	if !ok {
		return
	}
	s := b.Store
	var after *store.Task
	if req.After != nil {
		found, ok := s.FindTask(r.Context(), *req.After)
		if !ok {
			fail(w, r, core.FailTaskMoveAfter, nil)
			return
		}
		after = &found.Task
	}
	if refused := core.MoveRefusal(b.PlaceTask(r.Context(), id, after)); refused != nil {
		refuse(w, r, refused)
		return
	}
	moved, err := s.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, core.FailTaskNotFound, nil)
		return
	}
	reply.JSON(w, http.StatusOK, moved)
}
