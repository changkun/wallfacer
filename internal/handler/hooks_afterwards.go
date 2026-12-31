// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
)

var failHookNotStarted = failure.New(failure.Fault, "hook_not_started",
	"The hook could not be started.")

// runAgainAfterwards answers a request to run a hook again that ran once work was with others.
func runAgainAfterwards(w http.ResponseWriter, r *http.Request, run store.HookRun, again func(context.Context) error) {
	if run.Outcome == "" { // it has not ended yet
		fail(w, r, failHookAgain, nil)
		return
	}
	err := again(r.Context())
	switch {
	case core.HeldByHooks(err):
		fail(w, r, core.FailHooksToAllow, err)
	case errors.Is(err, runner.ErrOtherHook):
		fail(w, r, failHookAgain, err)
	case err != nil:
		fail(w, r, failHookNotStarted, err)
	default:
		reply.JSON(w, http.StatusOK, statusAnswer{Status: "running"})
	}
}

// releasedHooks has the runs of the hooks after the releases of a repository, the oldest first.
//
//ts:export ReleasedHooks
type releasedHooks struct {
	Runs []store.HookRun `json:"runs"`
}

// ListReleasedHooks answers with what has run on this computer after the releases of a
// repository.
func (b *Board) ListReleasedHooks(w http.ResponseWriter, r *http.Request) {
	folder := r.URL.Query().Get("folder")
	runs := slices.DeleteFunc(b.Store.Released().Runs(), func(run store.HookRun) bool { return run.Folder != folder })
	reply.JSON(w, http.StatusOK, releasedHooks{Runs: append([]store.HookRun{}, runs...)})
}

// ServeReleasedHookOutput answers with what a run after a release has printed, or follows it.
func (b *Board) ServeReleasedHookOutput(w http.ResponseWriter, r *http.Request) {
	run, released := r.PathValue("run"), b.Store.Released()
	b.serveRun(w, r, run, released.Runs(), func(context.Context) ([]byte, error) { return released.HookOutput(run) })
}

// RunReleasedHookAgain runs a hook again on the release after which it ran.
func (b *Board) RunReleasedHookAgain(w http.ResponseWriter, r *http.Request) {
	runs := b.Store.Released().Runs()
	at := slices.IndexFunc(runs, func(run store.HookRun) bool { return run.ID == r.PathValue("run") })
	if at < 0 {
		fail(w, r, failHookAgain, nil)
		return
	}
	runAgainAfterwards(w, r, runs[at], func(ctx context.Context) error { return b.RunAgainAfterRelease(ctx, runs[at]) })
}
