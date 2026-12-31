// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/evidence"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/reply"
)

var failEvidenceUnreadable = failure.New(failure.Fault, "evidence_unreadable",
	"What was checked could not be read. Try again.")

// evidenceAnswer has the requirements of a task, those that it was given first.
//
//ts:export Evidence
type evidenceAnswer struct {
	Requirements []evidence.Entry `json:"requirements"`
}

// GetEvidence answers with what the agents of a task have shown for each of its requirements.
// One that they have shown nothing for was not checked, also before they have begun.
func (b *Board) GetEvidence(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	task, err := b.Store.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, core.FailTaskNotFound, nil)
		return
	}
	shown, err := b.Store.Evidence(id)
	if err != nil {
		fail(w, r, failEvidenceUnreadable, err)
		return
	}
	reply.JSON(w, http.StatusOK, evidenceAnswer{Requirements: evidence.Carry(shown, task.Given())})
}

// ServeEvidence answers with a picture of the evidence.
func (b *Board) ServeEvidence(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	file, err := b.Store.EvidencePictures(id).Find(r.PathValue("file"))
	serveFile(w, r, file, err)
}
