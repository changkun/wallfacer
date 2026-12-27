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
	answer := shippingRecord{Tasks: []shipping.TaskName{}}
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
	named := func(id string) bool {
		return slices.ContainsFunc(answer.Changes, func(c record.Change) bool {
			return slices.ContainsFunc(c.Entries, func(e record.Entry) bool { return strings.HasPrefix(id, e.Task) })
		})
	}
	for _, t := range b.store.TasksForPrincipal(r.Context(), principalFromRequest(r), true) {
		if named(t.ID.String()) {
			answer.Tasks = append(answer.Tasks, shipping.TaskName{ID: t.ID, Title: t.Label()})
		}
	}
	httpjson.Write(w, http.StatusOK, answer)
}
