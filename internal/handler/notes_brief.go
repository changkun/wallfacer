// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/failure"
)

var failNoteNoEvent = failure.New(failure.Unprocessable, "note_no_event",
	"This note is not linked to an event.")

// OpenNoteOf answers with the note of an event, and makes one when there is none.
func (b *Board) OpenNoteOf(w http.ResponseWriter, r *http.Request, e calendar.Event) {
	n, err := b.Notes().ForEvent(e)
	answerNote(w, r, http.StatusOK, n, err)
}

// WriteNoteBrief has an agent write the brief of a note. The answer comes at once, and
// the note says how far it is.
func (b *Board) WriteNoteBrief(w http.ResponseWriter, r *http.Request) {
	n, err := b.WriteBrief(r.PathValue("note"), nil)
	answerNote(w, r, http.StatusAccepted, n, err)
}
