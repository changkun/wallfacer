// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
)

var failRemark = failure.New(failure.Invalid, "task_remark_invalid",
	"Enter a message of at most 2,000 characters.")

// AnswerRemarks puts what the person whose task it is says to the others on the task.
// They see it with the rest of it.
func (b *Board) AnswerRemarks(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	req, ok := decodeBody[struct {
		Text string `json:"text"`
	}](w, r)
	if !ok {
		return
	}
	text := strings.TrimSpace(req.Text)
	if text == "" || utf8.RuneCountInString(text) > coordinator.LongestRemark {
		fail(w, r, failRemark, nil)
		return
	}
	if err := b.SayOnTask(r.Context(), id, text); err != nil {
		failTeam(w, r, err, core.FailTaskNotSaved)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ReadRemarks says that the person has seen what others said about a task.
func (b *Board) ReadRemarks(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	if err := b.Store.RemarksRead(r.Context(), id); err != nil {
		fail(w, r, core.FailTaskNotSaved, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
