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

var failSpecChanges = failure.New(failure.Fault, "spec_changes_unread",
	"The changes since the last update of this spec could not be read.")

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
func (b *Board) StaleCandidates(w http.ResponseWriter, r *http.Request) {
	resp := staleCandidatesResponse{Candidates: []spec.StaleCandidate{}}
	for _, place := range b.SpecPlaces() {
		resp.Candidates = append(resp.Candidates, spec.StaleCandidates(r.Context(), place)...)
	}
	reply.JSON(w, http.StatusOK, resp)
}

//ts:export SpecChanges
type specChanges struct {
	Patch string `json:"patch"`
	Cut   bool   `json:"cut,omitzero"` // the patch is longer, and its end is left out
}

// SpecChanges answers with what has changed in the files that a spec affects since the spec was
// last updated.
func (b *Board) SpecChanges(w http.ResponseWriter, r *http.Request) {
	ask := r.URL.Query()
	places, ok := b.requireSpecPlaces(w, r, ask.Get("workspace"))
	if !ok {
		return
	}
	file, found := spec.Find(places, ask.Get("path"))
	if !found {
		fail(w, r, core.FailSpecNotFound, nil)
		return
	}
	patch, cut, err := file.ChangesSince(r.Context())
	if err != nil {
		fail(w, r, failSpecChanges, err)
		return
	}
	reply.JSON(w, http.StatusOK, specChanges{Patch: patch, Cut: cut})
}

// DismissAllStaleCandidates records for every stale candidate that it was looked
// at and still holds, in one commit for each folder.
func (b *Board) DismissAllStaleCandidates(w http.ResponseWriter, r *http.Request) {
	places, ok := b.requireSpecPlaces(w, r, "")
	if !ok {
		return
	}
	defer b.SharesSpecs(r.Context(), places)()
	dismissed := 0
	for _, place := range places {
		dismissed += spec.DismissStaleCandidates(r.Context(), place)
	}
	reply.JSON(w, http.StatusOK, staleDismissedResponse{Dismissed: dismissed})
}
