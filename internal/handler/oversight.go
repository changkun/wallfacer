// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/reply"
)

var failTaskOversight = newFailure(http.StatusInternalServerError, "task_oversight_unreadable",
	"The summary of the task could not be loaded. See the server log.")

// GetOversight returns the oversight summary for a task. The `?phase=` query
// parameter selects between the implementation-phase summary (default `impl`,
// generated asynchronously when the task transitions to waiting or done) and
// the test-phase summary (`test`, generated when a test run transitions back
// to waiting). Both phases share the same JSON envelope.
func (b *Board) GetOversight(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	s := b.store
	if _, err := s.GetTask(r.Context(), id); err != nil {
		fail(w, r, failTaskNotFound, nil)
		return
	}

	read := s.GetOversight
	if r.URL.Query().Get("phase") == "test" {
		read = s.GetTestOversight
	}

	oversight, err := read(id)
	if err != nil {
		fail(w, r, failTaskOversight, err)
		return
	}

	reply.JSON(w, http.StatusOK, *oversight)
}
