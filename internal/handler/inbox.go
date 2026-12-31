// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"time"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/reply"
)

var failInboxNotRead = failure.New(failure.Fault, "inbox_not_read",
	"The Inbox could not be loaded. See the server log.")

// GetInbox answers with what waits for the person.
func (h *Handler) GetInbox(w http.ResponseWriter, r *http.Request) {
	inbox, err := h.Inbox(r.Context(), time.Now())
	if err != nil {
		fail(w, r, failInboxNotRead, err)
		return
	}
	reply.JSON(w, http.StatusOK, inbox)
}
