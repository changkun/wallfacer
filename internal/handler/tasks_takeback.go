// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/reply"
)

// TakeBackTask makes a task that undoes what another one has landed. Git does it
// where it can, and then the new task is accepted at once. Where later work has
// changed the same files an agent does it, and the person sees the result first.
func (b *Board) TakeBackTask(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	task, refused := b.TakeWorkBack(r.Context(), id)
	if refused != nil {
		refuse(w, r, refused)
		return
	}
	reply.JSON(w, http.StatusCreated, task)
}
