// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/notes"
	"latere.ai/x/wallfacer/internal/reply"
)

var failNoteOfOther = failure.New(failure.Forbidden, "note_shared_by_other",
	"This note belongs to someone else. You can only edit its text.")

// ShareNote has everybody on the board of the team read a note and write in it.
func (b *Board) ShareNote(w http.ResponseWriter, r *http.Request) {
	d, ok := b.teamDesk(w, r)
	if !ok {
		return
	}
	n, err := d.ShareNote(context.WithoutCancel(r.Context()), r.PathValue("note"))
	if err != nil {
		failSharing(w, r, err, failNoteNotSaved)
		return
	}
	b.ToldOfNotes()
	reply.JSON(w, http.StatusOK, n)
}

// TakeNoteBack ends that a note is shared. It is gone here, too, when somebody else has
// shared it.
func (b *Board) TakeNoteBack(w http.ResponseWriter, r *http.Request) {
	d, ok := b.teamDesk(w, r)
	if !ok {
		return
	}
	if err := d.TakeNoteBack(context.WithoutCancel(r.Context()), r.PathValue("note")); err != nil {
		failSharing(w, r, err, failNoteNotSaved)
		return
	}
	b.ToldOfNotes()
	w.WriteHeader(http.StatusNoContent)
}

// failSharing answers for a note about which the server of the team was asked.
func failSharing(w http.ResponseWriter, r *http.Request, err error, otherwise failure.Failure) {
	if errors.Is(err, notes.ErrNotFound) || errors.Is(err, notes.ErrRecord) || errors.Is(err, notes.ErrNotYours) {
		failNote(w, r, err, otherwise)
		return
	}
	failTeam(w, r, err, otherwise)
}
