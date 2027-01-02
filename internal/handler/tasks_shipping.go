// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/shipping"
)

// taskShipping is how far the work of a task has come, in each repository that it
// changed. There is nothing before it is accepted, and while a finished task goes on
// it is about the work that has landed.
//
//ts:export TaskShipping
type taskShipping struct {
	Ways []shipping.Way `json:"ways"`
}

// TaskShipping answers with how far the work of a task has come.
func (b *Board) TaskShipping(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	task, err := b.Store.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, core.FailTaskNotFound, nil)
		return
	}
	reply.JSON(w, http.StatusOK, taskShipping{Ways: b.WaysOf(r.Context(), task)})
}
