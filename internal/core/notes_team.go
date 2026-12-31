// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"errors"

	joining "latere.ai/x/wallfacer/internal/joining/client"
	teamboards "latere.ai/x/wallfacer/internal/teamboard/client"
)

// RemoveNote deletes a note for everybody. The server of a team that this computer has left is
// not asked, because it would not listen.
func (b *Board) RemoveNote(ctx context.Context, id string) error {
	n, err := b.Notes().Read(id)
	if err != nil {
		return err
	}
	if d := b.Desk(); d != nil && n.Shared != nil && !n.IsCopy() {
		if err := d.TakeNoteBack(ctx, id); err != nil && !errors.Is(err, joining.ErrGone) && !errors.Is(err, teamboards.ErrNoServer) {
			return err
		}
	}
	return b.Notes().Delete(id)
}

// ToldOfNotes has the others get what was written in the notes that they share.
func (b *Board) ToldOfNotes() {
	if d := b.Desk(); d != nil {
		d.NoteWritten()
		b.BoardsChanged()
	}
}
