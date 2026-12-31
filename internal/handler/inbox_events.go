// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"latere.ai/x/wallfacer/internal/reply"
)

type eventRequest struct {
	ID string `json:"id"` // of the event, as an item of the Inbox has it
}

// CreateFromEvent puts the task for an event into the backlog.
func (b *Board) CreateFromEvent(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[eventRequest](w, r)
	if !ok {
		return
	}
	task, refused := b.TaskFromEvent(r.Context(), req.ID, true)
	if refused != nil {
		refuse(w, r, refused)
		return
	}
	b.BoardsChanged()
	reply.JSON(w, http.StatusCreated, task)
}

// IgnoreEvent takes an event out of the Inbox without a task.
func (b *Board) IgnoreEvent(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[eventRequest](w, r)
	if !ok {
		return
	}
	if refused := b.DropEvent(req.ID); refused != nil {
		refuse(w, r, refused)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
