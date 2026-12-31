// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/reply"
)

var failTaskOversight = failure.New(failure.Fault, "task_oversight_unreadable",
	"The summary of the task could not be loaded. See the server log.")

// GetOversight returns the summary of what the agents of a task did, which is written when the
// task waits or is done. With `?phase=test` it is the one of the tests that agents of their own
// made in earlier versions.
func (b *Board) GetOversight(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	s := b.Store
	if _, err := s.GetTask(r.Context(), id); err != nil {
		fail(w, r, core.FailTaskNotFound, nil)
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
