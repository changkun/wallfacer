// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/record"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/shipping"
)

var (
	failRecordQuestion = newFailure(http.StatusBadRequest, "record_question_invalid",
		"The record has no such part. Open it again from the beginning.")
	failRecordUnread = newFailure(http.StatusInternalServerError, "record_not_read",
		"The history of this repository could not be read. The server log has the reason.")
	failCommitGone = newFailure(http.StatusNotFound, "commit_not_found",
		"This repository does not have the commit.")
)

// GetRecord answers with what came onto the branch of a repository, who accepted it, and
// what had looked at it before.
func (b *Board) GetRecord(w http.ResponseWriter, r *http.Request) {
	ask := r.URL.Query()
	folder := ask.Get("folder")
	if !b.requireGitFolder(w, r, folder) {
		return
	}
	var page record.Page
	newest, err := shipping.Newest(r.Context(), folder)
	if err == nil {
		page, err = record.Read(r.Context(), folder, newest, ask.Get("from"), record.Only(ask.Get("only")))
	}
	switch {
	case errors.Is(err, record.ErrQuestion):
		fail(w, r, failRecordQuestion, nil)
		return
	case errors.Is(err, shipping.ErrNoBranch):
		page.Changes = []record.Change{}
	case err != nil:
		fail(w, r, failRecordUnread, err)
		return
	}
	reply.JSON(w, http.StatusOK, page)
}

// tasksOf returns the tasks that made a change of a folder, as far as whoever asks can open
// them here.
func (b *Board) tasksOf(r *http.Request, folder string, change record.Change) []shipping.TaskName {
	tasks := []shipping.TaskName{}
	for _, t := range b.store.TasksForPrincipal(r.Context(), principalFromRequest(r), true) {
		named := slices.ContainsFunc(change.Entries, func(e record.Entry) bool { return strings.HasPrefix(t.ID.String(), e.Task) })
		if named || t.CommitHashes[folder] == change.Commit {
			tasks = append(tasks, shipping.TaskName{ID: t.ID, Title: t.Label()})
		}
	}
	return tasks
}

// shippedChange is one change with all that the page about it shows.
//
//ts:export ShippedChange
type shippedChange struct {
	record.Whole
	// Tasks are those that the record names, and the one that made the commit where nothing
	// is recorded.
	Tasks []shipping.TaskName `json:"tasks"`
}

// GetCommit answers with the change that ended with a commit: its message, its record and
// what it does to the files.
func (b *Board) GetCommit(w http.ResponseWriter, r *http.Request) {
	ask := r.URL.Query()
	folder := ask.Get("folder")
	if !b.requireGitFolder(w, r, folder) {
		return
	}
	whole, err := record.Of(r.Context(), folder, ask.Get("commit"))
	switch {
	case errors.Is(err, record.ErrNoCommit):
		fail(w, r, failCommitGone, err)
	case err != nil:
		fail(w, r, failRecordUnread, err)
	default:
		reply.JSON(w, http.StatusOK, shippedChange{Whole: whole, Tasks: b.tasksOf(r, folder, whole.Change)})
	}
}
