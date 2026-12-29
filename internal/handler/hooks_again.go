// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"net/http"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/work"
)

var (
	failHookAgain = newFailure(http.StatusConflict, "hook_not_repeatable",
		"This check cannot run again. Reload the task to see its latest checks.")
	failReviewMethod = newFailure(http.StatusUnprocessableEntity, "review_method_unknown",
		"Choose how to review the work.")
)

// ReviewTask has other agents review the work of a waiting task now, by the method that the
// person has chosen.
func (b *Board) ReviewTask(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	req, ok := decodeBody[struct {
		Review hooks.Method `json:"review"`
	}](w, r)
	if !ok {
		return
	}
	if !req.Review.Known() {
		fail(w, r, failReviewMethod, nil)
		return
	}
	answerChecking(w, r, b.work.Review(r.Context(), id, req.Review))
}

// RunHookAgain checks the work of a waiting task again by a hook that ran when its agent was done,
// or by its review.
func (b *Board) RunHookAgain(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	answerChecking(w, r, b.work.RunHook(r.Context(), id, r.PathValue("run")))
}

func answerChecking(w http.ResponseWriter, r *http.Request, err error) {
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
