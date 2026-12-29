// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/reply"
)

var failHookMoment = newFailure(http.StatusUnprocessableEntity, "hook_moment_not_repeatable",
	"Only checks of finished work can run again.")

// RunHooks runs the hooks of a waiting task again that ran when its agent was done.
func (b *Board) RunHooks(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	req, ok := decodeBody[struct {
		Moment hooks.Moment `json:"moment"`
	}](w, r)
	if !ok {
		return
	}
	if req.Moment != hooks.Done {
		fail(w, r, failHookMoment, nil)
		return
	}
	if refused := workRefusal(b.work.Check(r.Context(), id), failTaskNotWaiting); refused != nil {
		refused.answer(w, r)
		return
	}
	reply.JSON(w, http.StatusOK, statusAnswer{Status: "running"})
}
