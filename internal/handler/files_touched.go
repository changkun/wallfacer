// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"slices"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/shipping"
)

// touchedFiles bounds a list of which a person reads the beginning.
const touchedFiles = 200

var failTouchedUnread = failure.New(failure.Fault, "touched_files_not_read",
	"What tasks changed could not be read. See the server log.")

// ListTouchedFiles answers with the files of the workspace that a task changed last, as far
// as whoever asks can open the task.
func (b *Board) ListTouchedFiles(w http.ResponseWriter, r *http.Request) {
	work := core.WorkOfTasks(b.Store.ListTasks(r.Context(), true))
	files := []shipping.TouchedFile{}
	for _, folder := range b.Folders() {
		if !gitref.HasCommit(folder) {
			continue
		}
		touched, err := shipping.Touched(r.Context(), folder, work)
		if err != nil {
			fail(w, r, failTouchedUnread, err)
			return
		}
		files = append(files, touched...)
	}
	slices.SortStableFunc(files, func(a, b shipping.TouchedFile) int { return b.At.Compare(a.At) })
	reply.JSON(w, http.StatusOK, files[:min(len(files), touchedFiles)])
}
