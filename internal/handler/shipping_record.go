// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/record"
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

// shippingRecord is a part of what git keeps of the changes of a repository, with those of
// their tasks that are still here.
//
//ts:export ShippingRecord
type shippingRecord struct {
	record.Page
	Tasks []shipping.TaskName `json:"tasks"`
}

// GetRecord answers with what came onto the branch of a repository, who accepted it, and
// what had looked at it before.
func (b *Board) GetRecord(w http.ResponseWriter, r *http.Request) {
	ask := r.URL.Query()
	folder := ask.Get("folder")
	if !b.requireGitFolder(w, r, folder) {
		return
	}
	var answer shippingRecord
	newest, err := shipping.Newest(r.Context(), folder)
	if err == nil {
		answer.Page, err = record.Read(r.Context(), folder, newest, ask.Get("from"), record.Only(ask.Get("only")))
	}
	switch {
	case errors.Is(err, record.ErrQuestion):
		fail(w, r, failRecordQuestion, nil)
		return
	case errors.Is(err, shipping.ErrNoBranch):
		answer.Changes = []record.Change{}
	case err != nil:
		fail(w, r, failRecordUnread, err)
		return
	}
	answer.Tasks = b.tasksIn(r, answer.Changes...)
	httpjson.Write(w, http.StatusOK, answer)
}

// tasksIn returns the tasks that changes name, as far as whoever asks can open them here.
func (b *Board) tasksIn(r *http.Request, changes ...record.Change) []shipping.TaskName {
	named := func(id string) bool {
		return slices.ContainsFunc(changes, func(c record.Change) bool {
			return slices.ContainsFunc(c.Entries, func(e record.Entry) bool { return strings.HasPrefix(id, e.Task) })
		})
	}
	tasks := []shipping.TaskName{}
	for _, t := range b.store.TasksForPrincipal(r.Context(), principalFromRequest(r), true) {
		if named(t.ID.String()) {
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
		httpjson.Write(w, http.StatusOK, shippedChange{Whole: whole, Tasks: b.tasksIn(r, whole.Change)})
	}
}
