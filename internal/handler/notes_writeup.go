// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"latere.ai/x/wallfacer/internal/failure"
)

var (
	failNoteWriting = failure.New(failure.Conflict, "note_being_written_up",
		"This note is already being summarized.")
	failNoteWritten = failure.New(failure.Conflict, "note_written_up",
		"This note is already summarized.")
	failNoteEmpty = failure.New(failure.Unprocessable, "note_empty",
		"The note is empty. Type something or add a transcript first.")
)

// WriteUpNote has an agent write up a note. The answer comes at once, and the note says
// how far it is.
func (b *Board) WriteUpNote(w http.ResponseWriter, r *http.Request) {
	n, err := b.WriteUp(r.Context(), r.PathValue("note"), nil)
	answerNote(w, r, http.StatusAccepted, n, err)
}
