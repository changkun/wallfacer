// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

var failHookAgain = failure.New(failure.Conflict, "hook_not_repeatable",
	"This check cannot run again. Reload the task to see its latest checks.")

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
		unknown, _ := hooks.Failure(hooks.ErrMethod)
		fail(w, r, unknown, nil)
		return
	}
	answerChecking(w, r, b.Work.Review(r.Context(), id, req.Review))
}

// RunHookAgain runs a hook of a task again: one that ran when the agent of a waiting task was
// done, its review, or one that ran after its work had landed.
func (b *Board) RunHookAgain(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	task, err := b.Store.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, core.FailTaskNotFound, nil)
		return
	}
	run := r.PathValue("run")
	if at := slices.IndexFunc(task.Hooks, func(h store.HookRun) bool { return h.ID == run && h.Moment == hooks.Landed }); at >= 0 {
		runAgainAfterwards(w, r, task.Hooks[at], func(ctx context.Context) error { return b.Runner.RunAgainAfterLanding(ctx, id, task.Hooks[at]) })
		return
	}
	answerChecking(w, r, b.Work.RunHook(r.Context(), id, run))
}

func answerChecking(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, work.ErrNotRepeatable) {
		fail(w, r, failHookAgain, nil)
		return
	}
	if refused := core.WorkRefusal(err, core.FailTaskNotWaiting); refused != nil {
		refuse(w, r, refused)
		return
	}
	reply.JSON(w, http.StatusOK, statusAnswer{Status: "running"})
}
