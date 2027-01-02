// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/reply"
)

// touchedFiles bounds a list of which a person reads the beginning.
const touchedFiles = 200

var failTouchedUnread = failure.New(failure.Fault, "touched_files_not_read",
	"What tasks changed could not be read. See the server log.")

// ListTouchedFiles answers with the files of the workspace that a task changed last, as far
// as whoever asks can open the task.
func (b *Board) ListTouchedFiles(w http.ResponseWriter, r *http.Request) {
	files, err := b.TouchedFiles(r.Context())
	if err != nil {
		fail(w, r, failTouchedUnread, err)
		return
	}
	reply.JSON(w, http.StatusOK, files[:min(len(files), touchedFiles)])
}
