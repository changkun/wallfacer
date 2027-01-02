// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"net/http"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/record"
	"latere.ai/x/wallfacer/internal/reply"
)

var (
	failRecordUnread = failure.New(failure.Fault, "record_not_read",
		"The history of this repository could not be read. See the server log.")
	failCommitGone = failure.New(failure.NotFound, "commit_not_found",
		"This repository does not have the commit.")
)

// GetCommit answers with the change that ended with a commit: its message, its record and
// what it does to the files. It is called what the lists of changes call it.
func (b *Board) GetCommit(w http.ResponseWriter, r *http.Request) {
	ask := r.URL.Query()
	folder := ask.Get("folder")
	if !b.requireGitFolder(w, r, folder) {
		return
	}
	change, err := b.LookIntoChange(r.Context(), folder, ask.Get("commit"))
	switch {
	case errors.Is(err, record.ErrNoCommit):
		fail(w, r, failCommitGone, err)
	case err != nil:
		fail(w, r, failRecordUnread, err)
	default:
		reply.JSON(w, http.StatusOK, change)
	}
}
