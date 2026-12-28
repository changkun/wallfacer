// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"

	joining "latere.ai/x/wallfacer/internal/joining/client"
	"latere.ai/x/wallfacer/internal/notes"
	"latere.ai/x/wallfacer/internal/reply"
	teamboards "latere.ai/x/wallfacer/internal/teamboard/client"
)

var failNoteOfOther = newFailure(http.StatusForbidden, "note_shared_by_other",
	"Somebody else has shared this note. You can write in it, and the rest is up to them.")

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
	b.toldOfNotes()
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
	b.toldOfNotes()
	w.WriteHeader(http.StatusNoContent)
}

// failSharing answers for a note about which the server of the team was asked.
func failSharing(w http.ResponseWriter, r *http.Request, err error, otherwise failure) {
	if errors.Is(err, notes.ErrNotFound) || errors.Is(err, notes.ErrRecord) || errors.Is(err, notes.ErrNotYours) {
		failNote(w, r, err, otherwise)
		return
	}
	failTeam(w, r, err, otherwise)
}

// deleteNote deletes a note for everybody. The server of a team that this computer has left is
// not asked, because it would not listen.
func (b *Board) deleteNote(ctx context.Context, id string) error {
	n, err := b.Notes().Read(id)
	if err != nil {
		return err
	}
	if d := b.desk.Load(); d != nil && n.Shared != nil && !n.IsCopy() {
		if err := d.TakeNoteBack(ctx, id); err != nil && !errors.Is(err, joining.ErrGone) && !errors.Is(err, teamboards.ErrNoServer) {
			return err
		}
	}
	return b.Notes().Delete(id)
}

// toldOfNotes has the others get what was written in the notes that they share.
func (b *Board) toldOfNotes() {
	if d := b.desk.Load(); d != nil {
		d.NoteWritten()
		b.boards.changed.Publish(struct{}{})
	}
}
