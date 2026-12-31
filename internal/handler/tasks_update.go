// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/reply"
)

// UpdateTask answers PATCH …/tasks/{id} with the task after the change.
func (b *Board) UpdateTask(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	c, ok := decodeBody[core.TaskChange](w, r)
	if !ok {
		return
	}
	s := b.Store
	if refused := b.ChangeTask(r.Context(), s, id, c); refused != nil {
		refuse(w, r, refused)
		return
	}
	task, err := s.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, core.FailTaskNotSaved, err)
		return
	}
	reply.JSON(w, http.StatusOK, task)
}
