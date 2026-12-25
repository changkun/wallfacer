// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/spec"
)

//ts:export SpecStaleCandidates
type staleCandidatesResponse struct {
	Candidates []spec.StaleCandidate `json:"candidates"`
}

//ts:export SpecStaleDismissed
type staleDismissedResponse struct {
	Dismissed int `json:"dismissed"` // number of specs
}

// StaleCandidates lists the complete specs whose files were changed after the
// spec was last updated, which happens when code is changed without a spec.
// Nothing is changed.
func (h *Handler) StaleCandidates(w http.ResponseWriter, r *http.Request) {
	resp := staleCandidatesResponse{Candidates: []spec.StaleCandidate{}}
	for _, folder := range h.visibleWorkspaces(r.Context()) {
		resp.Candidates = append(resp.Candidates, spec.StaleCandidates(r.Context(), folder)...)
	}
	httpjson.Write(w, http.StatusOK, resp)
}

// DismissAllStaleCandidates records for every stale candidate that it was looked
// at and still holds, in one commit for each folder.
func (h *Handler) DismissAllStaleCandidates(w http.ResponseWriter, r *http.Request) {
	if !h.requireVisibleWorkspace(w, r) {
		return
	}
	folders, ok := h.requireSpecFolders(w, r, "")
	if !ok {
		return
	}
	dismissed := 0
	for _, folder := range folders {
		dismissed += spec.DismissStaleCandidates(r.Context(), folder)
	}
	httpjson.Write(w, http.StatusOK, staleDismissedResponse{Dismissed: dismissed})
}
