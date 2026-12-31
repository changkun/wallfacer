// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"slices"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/spec"
)

var failSpecAction = failure.New(failure.Invalid, "spec_action_unknown",
	"This action is not available. Reload the page.")

// specTransitionRequest asks for one step in the life of specs. Dispatch and
// undispatch take Paths, every other action takes Path.
type specTransitionRequest struct {
	Action string `json:"action"`
	// Workspace is the folder that the paths are relative to. Without it the
	// first folder of the workspace that has the path is used.
	Workspace string   `json:"workspace,omitempty"`
	Path      string   `json:"path,omitempty"`
	Paths     []string `json:"paths,omitempty"`
	Run       bool     `json:"run,omitzero"` // start the tasks of dispatched specs
}

// specTransitionResponse is the answer to every action on a single spec.
//
//ts:export SpecTransitionResult
type specTransitionResponse struct {
	Path   string      `json:"path"`
	Status spec.Status `json:"status"` // the one the spec has now
}

// SpecTransition is the one entry point for every step in the life of a spec
// (POST …/specs/transition).
func (b *Board) SpecTransition(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[specTransitionRequest](w, r)
	if !ok {
		return
	}
	places, ok := b.requireSpecPlaces(w, r, req.Workspace)
	if !ok {
		return
	}
	defer b.SharesSpecs(r.Context(), places)()
	switch act := core.SpecActions[req.Action]; {
	case req.Action == "dispatch":
		answer, refused := b.DispatchSpecs(r.Context(), places, req.Paths, req.Run)
		if refused != nil {
			refuse(w, r, refused)
			return
		}
		reply.JSON(w, http.StatusCreated, answer)
	case req.Action == "undispatch":
		b.undispatchSpecs(w, r, places, req)
	case act == nil:
		failWith(w, r, failSpecAction, nil, map[string]any{"action": req.Action})
	default:
		status, refused := b.ActOnSpec(r.Context(), places, req.Path, act)
		if refused != nil {
			refuse(w, r, refused)
			return
		}
		reply.JSON(w, http.StatusOK, specTransitionResponse{Path: req.Path, Status: status})
	}
}

// requireSpecPlaces returns where to look for the specs of a request: at those of the named
// folder, or of all folders. It answers the request when it returns false.
func (b *Board) requireSpecPlaces(w http.ResponseWriter, r *http.Request, named string) ([]spec.Place, bool) {
	places := b.SpecPlaces()
	switch i := slices.IndexFunc(places, func(p spec.Place) bool { return p.Folder == named }); {
	case len(places) == 0:
		fail(w, r, core.FailNoWorkspace, nil)
		return nil, false
	case named == "":
		return places, true
	case i < 0:
		fail(w, r, core.FailFolderNotInWorkspace, nil)
		return nil, false
	default:
		return places[i : i+1], true
	}
}
