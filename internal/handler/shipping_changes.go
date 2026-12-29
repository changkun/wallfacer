// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"net/http"

	"latere.ai/x/wallfacer/internal/record"
	"latere.ai/x/wallfacer/internal/release"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/shipping"
)

var (
	failChangesQuestion = newFailure(http.StatusBadRequest, "shipping_changes_question_invalid",
		"This list has no such part. Reload the page.")
	failChangesRelease = newFailure(http.StatusNotFound, "release_not_found",
		"This repository has no such release.")
	failReleasesUnread = newFailure(http.StatusInternalServerError, "releases_not_read",
		"The releases of this repository could not be read. See the server log.")
	failReleaseCommitGone = newFailure(http.StatusConflict, "release_commit_not_waiting",
		"This commit is released already, or is not on the branch any more. Close this window and choose again.")
	failChangesUnread = newFailure(http.StatusInternalServerError, "shipping_changes_not_read",
		"The commits of this repository could not be read. See the server log.")
)

// GetShippingChanges answers with a part of what came with a release of a repository, or of
// what is not released: the task that made each change, who accepted it, and what had looked
// at it before.
func (b *Board) GetShippingChanges(w http.ResponseWriter, r *http.Request) {
	ask := r.URL.Query()
	folder := ask.Get("folder")
	if !b.requireGitFolder(w, r, folder) {
		return
	}
	work := workOf(b.store.TasksForPrincipal(r.Context(), principalFromRequest(r), true))
	question := shipping.Question{Release: ask.Get("release"), From: ask.Get("from"), Only: record.Only(ask.Get("only"))}
	changes, err := shipping.Changes(r.Context(), folder, question, work)
	switch {
	case errors.Is(err, record.ErrQuestion):
		fail(w, r, failChangesQuestion, err)
	case errors.Is(err, release.ErrNoRelease):
		fail(w, r, failChangesRelease, err)
	case err != nil:
		fail(w, r, failChangesUnread, err)
	default:
		reply.JSON(w, http.StatusOK, changes)
	}
}

// GetShippingReleases answers with the releases of a repository that came before one, which the
// page has no room for.
func (b *Board) GetShippingReleases(w http.ResponseWriter, r *http.Request) {
	ask := r.URL.Query()
	folder := ask.Get("folder")
	if !b.requireGitFolder(w, r, folder) {
		return
	}
	work := workOf(b.store.TasksForPrincipal(r.Context(), principalFromRequest(r), true))
	releases, err := shipping.OlderReleases(r.Context(), folder, ask.Get("before"), work)
	switch {
	case errors.Is(err, release.ErrNoRelease):
		fail(w, r, failChangesRelease, err)
	case err != nil:
		fail(w, r, failReleasesUnread, err)
	default:
		reply.JSON(w, http.StatusOK, releases)
	}
}

// GetReleaseDraft answers with the version and the notes that a release of a commit begins with.
func (b *Board) GetReleaseDraft(w http.ResponseWriter, r *http.Request) {
	ask := r.URL.Query()
	folder := ask.Get("folder")
	if !b.requireGitFolder(w, r, folder) {
		return
	}
	source := b.shippingOf(r.Context(), folder, b.record().ShippingFor(folder))
	draft, err := source.Draft(ask.Get("commit"), workOf(b.store.TasksForPrincipal(r.Context(), principalFromRequest(r), true)))
	switch {
	case source.Unread: // the log has the cause
		fail(w, r, failChangesUnread, nil)
	case err != nil:
		fail(w, r, failReleaseCommitGone, err)
	default:
		reply.JSON(w, http.StatusOK, draft)
	}
}
