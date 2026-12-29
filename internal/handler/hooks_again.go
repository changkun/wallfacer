// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

var failHookAgain = newFailure(http.StatusConflict, "hook_not_repeatable",
	"This check cannot run again. Reload the task to see its latest checks.")

// RunHookAgain runs a hook of a task again: one that ran when the agent of a waiting task was
// done, or one that ran after its work had landed.
func (b *Board) RunHookAgain(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	task, err := b.store.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, failTaskNotFound, nil)
		return
	}
	run := r.PathValue("run")
	if at := slices.IndexFunc(task.Hooks, func(h store.HookRun) bool { return h.ID == run && h.Moment == hooks.Landed }); at >= 0 {
		runAgainAfterwards(w, r, task.Hooks[at], func(ctx context.Context) error { return b.runner.RunAgainAfterLanding(ctx, id, task.Hooks[at]) })
		return
	}
	err = b.work.RunHook(r.Context(), id, run)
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
