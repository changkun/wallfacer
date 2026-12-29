// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"net/http"
	"strconv"

	"latere.ai/x/wallfacer/internal/release"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/shipping"
)

var (
	failChangesQuestion = newFailure(http.StatusBadRequest, "shipping_changes_question_invalid",
		"This list has no such part. Load the page again.")
	failChangesRelease = newFailure(http.StatusNotFound, "release_not_found",
		"This repository has no such release.")
	failChangesUnread = newFailure(http.StatusInternalServerError, "shipping_changes_not_read",
		"The commits of this repository could not be read. The server log has the reason.")
)

// GetShippingChanges answers with a part of what came with a release of a repository, or of
// what is not released.
func (b *Board) GetShippingChanges(w http.ResponseWriter, r *http.Request) {
	ask := r.URL.Query()
	folder := ask.Get("folder")
	if !b.requireGitFolder(w, r, folder) {
		return
	}
	after := 0
	if part := ask.Get("after"); part != "" {
		var err error
		if after, err = strconv.Atoi(part); err != nil || after < 0 {
			fail(w, r, failChangesQuestion, err)
			return
		}
	}
	work := workOf(b.store.TasksForPrincipal(r.Context(), principalFromRequest(r), true))
	changes, err := shipping.Changes(r.Context(), folder, ask.Get("release"), after, work)
	switch {
	case errors.Is(err, release.ErrNoRelease):
		fail(w, r, failChangesRelease, err)
	case err != nil:
		fail(w, r, failChangesUnread, err)
	default:
		reply.JSON(w, http.StatusOK, changes)
	}
}
