// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"net/http"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/work"
)

var failHookAgain = newFailure(http.StatusConflict, "hook_not_repeatable",
	"This check cannot run again. Reload the task to see its latest checks.")

// RunHookAgain runs a hook of a waiting task again that ran when its agent was done.
func (b *Board) RunHookAgain(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	err := b.work.RunHook(r.Context(), id, r.PathValue("run"))
	if errors.Is(err, work.ErrNotRepeatable) {
		fail(w, r, failHookAgain, nil)
		return
	}
	if refused := workRefusal(err, failTaskNotWaiting); refused != nil {
		refused.answer(w, r)
		return
	}
	reply.JSON(w, http.StatusOK, statusAnswer{Status: "running"})
}
