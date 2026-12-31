// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/spec"
)

var failSpecsNotUndispatched = failure.New(failure.Invalid, "spec_undispatch_refused",
	"No tasks were removed. The specs that prevented it are listed below.")

//ts:export SpecUndispatchResult
type undispatchResponse struct {
	Undispatched []core.SpecTask  `json:"undispatched"`
	Errors       []core.SpecError `json:"errors"`
}

// undispatchSpecs cancels the tasks of dispatched specs and makes the specs
// validated and free of a task again.
func (b *Board) undispatchSpecs(w http.ResponseWriter, r *http.Request, places []spec.Place, req *specTransitionRequest) {
	if len(req.Paths) == 0 {
		fail(w, r, core.FailSpecPathMissing, nil)
		return
	}
	s := b.Store
	resp := undispatchResponse{Undispatched: []core.SpecTask{}, Errors: []core.SpecError{}}
	var changed []spec.Change
	for _, path := range req.Paths {
		change, taskID, refused := b.UndispatchSpec(r.Context(), s, places, path)
		if refused != nil {
			resp.Errors = append(resp.Errors, core.NewSpecError(path, refused))
			continue
		}
		changed = append(changed, change)
		resp.Undispatched = append(resp.Undispatched, core.SpecTask{SpecPath: path, TaskID: taskID})
	}
	spec.CommitAll(r.Context(), changed, "undispatch")
	if len(changed) == 0 {
		failWith(w, r, failSpecsNotUndispatched, nil, map[string]any{"errors": resp.Errors})
		return
	}
	reply.JSON(w, http.StatusOK, resp)
}
