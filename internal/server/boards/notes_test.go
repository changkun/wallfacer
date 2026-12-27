// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package boards_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/server/boards"
	"latere.ai/x/wallfacer/internal/server/tables"
	"latere.ai/x/wallfacer/internal/teamboard"
)

// share has a person share a note, and returns its ID.
func (b *team) share(c boards.Caller, text string) string {
	b.Helper()
	id := uuid.NewString()
	_, err := b.PutNote(b.Context(), c, b.board, id, teamboard.NoteChange{NoteText: teamboard.NoteText{Text: text}})
	b.ok(err)
	return id
}

func TestSharedNotes(t *testing.T) {
	each(t, func(b *team) {
		ctx, id := b.Context(), uuid.NewString()
		if b.look(b.bob, 0).NotesAt != 0 {
			b.Error("a board without notes says that one has changed")
		}
		text := teamboard.NoteText{Title: "The launch", Text: "On Monday", At: time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC), People: []string{"Ada", "Bob"}, Project: "p1"}
		n, err := b.PutNote(ctx, b.bob, b.board, id, teamboard.NoteChange{NoteText: text})
		b.ok(err)
		want := teamboard.Note{ID: id, NoteText: text, SharedBy: b.bob.Person, ChangedBy: b.bob.Person, Version: 1}
		if !reflect.DeepEqual(n, want) {
			b.Errorf("the note is %+v", n)
		}
		b.notes(teamboard.NoteVersion{ID: id, Version: 1})
		if v := b.look(b.ada, 0); v.NotesAt != v.Revision {
			b.Errorf("the note changed at %d of %d", v.NotesAt, v.Revision)
		}

		// A computer that did not hear the answer shares it once more, and nobody else can.
		other := text
		other.Text = "On Tuesday"
		n, err = b.PutNote(ctx, b.bob, b.board, id, teamboard.NoteChange{NoteText: other})
		b.ok(err)
		if !reflect.DeepEqual(n, want) {
			b.Errorf("shared once more it is %+v", n)
		}
		_, err = b.PutNote(ctx, b.ada, b.board, id, teamboard.NoteChange{NoteText: other})
		b.is(err, boards.ErrOvertaken)

		// Everybody changes it, and nobody what they did not see.
		_, err = b.PutNote(ctx, b.ada, b.board, id, teamboard.NoteChange{NoteText: other, Version: 1})
		b.ok(err)
		_, err = b.PutNote(ctx, b.bob, b.board, id, teamboard.NoteChange{NoteText: text, Version: 1})
		b.is(err, boards.ErrOvertaken)
		want.NoteText, want.ChangedBy, want.Version = other, b.ada.Person, 2
		if n, err := b.Note(ctx, b.bob, b.board, id); err != nil || !reflect.DeepEqual(n, want) {
			b.Errorf("the note is %+v, %v", n, err)
		}
		b.notes(teamboard.NoteVersion{ID: id, Version: 2})

		// What happens on the board is no news of its notes.
		before := b.look(b.bob, 0)
		b.write(b.ada, "First")
		if v := b.look(b.bob, 0); v.NotesAt != before.NotesAt || v.Revision == before.Revision {
			b.Errorf("after a task: %d of %d, before %d of %d", v.NotesAt, v.Revision, before.NotesAt, before.Revision)
		}
	})
}

// notes checks which notes the board has.
func (b *team) notes(want ...teamboard.NoteVersion) {
	b.Helper()
	list, err := b.Notes(b.Context(), b.ada, b.board)
	b.ok(err)
	if !reflect.DeepEqual(list, append([]teamboard.NoteVersion{}, want...)) {
		b.Errorf("the notes are %+v, want %+v", list, want)
	}
}

func TestANoteIsTakenBack(t *testing.T) {
	each(t, func(b *team) {
		ctx := b.Context()
		of := map[string]string{"ada": b.share(b.ada, "Of Ada"), "bob": b.share(b.bob, "Of Bob")}
		b.is(b.TakeNoteBack(ctx, b.bob, b.board, of["ada"]), boards.ErrNotShared)
		before := b.look(b.ada, 0).NotesAt
		// The board is Ada's.
		b.ok(b.TakeNoteBack(ctx, b.ada, b.board, of["bob"]))
		if b.look(b.ada, 0).NotesAt == before {
			b.Error("that a note is gone is no news")
		}
		b.notes(teamboard.NoteVersion{ID: of["ada"], Version: 1})
		_, err := b.Note(ctx, b.bob, b.board, of["bob"])
		b.is(err, boards.ErrNotFound)

		// It does not come back by a change of somebody who still has it.
		_, err = b.PutNote(ctx, b.bob, b.board, of["bob"], teamboard.NoteChange{Version: 1})
		b.is(err, boards.ErrNotFound)
		b.is(b.TakeNoteBack(ctx, b.bob, b.board, of["bob"]), boards.ErrNotFound)

		// Who has shared it can share it again.
		_, err = b.PutNote(ctx, b.bob, b.board, of["bob"], teamboard.NoteChange{NoteText: teamboard.NoteText{Text: "Again"}})
		b.ok(err)
	})
}

// Two boards can have a note with the same ID, and neither changes the other one.
func TestANoteOfAnotherBoard(t *testing.T) {
	each(t, func(b *team) {
		ctx, id := b.Context(), b.share(b.ada, "Of the app")
		other := uuid.NewString()
		b.ok(b.Share(ctx, b.ada, teamboard.NewBoard{ID: other, Name: "Other", Keys: keys}))
		_, err := b.Note(ctx, b.ada, other, id)
		b.is(err, boards.ErrNotFound)
		_, err = b.PutNote(ctx, b.ada, other, id, teamboard.NoteChange{Version: 1})
		b.is(err, boards.ErrNotFound)
		b.is(b.TakeNoteBack(ctx, b.ada, other, id), boards.ErrNotFound)
		_, err = b.PutNote(ctx, b.ada, other, id, teamboard.NoteChange{NoteText: teamboard.NoteText{Text: "Another"}})
		b.ok(err)
		b.ok(b.TakeNoteBack(ctx, b.ada, other, id))
		if n, err := b.Note(ctx, b.bob, b.board, id); err != nil || n.Text != "Of the app" {
			b.Errorf("the note is %+v, %v", n, err)
		}
	})
}

func TestNotesThatABoardDoesNotTake(t *testing.T) {
	b := newTeam(t, tables.NewMemory())
	long := teamboard.NoteText{Text: strings.Repeat("x", teamboard.LongestNote+1)}
	_, err := b.PutNote(t.Context(), b.ada, b.board, uuid.NewString(), teamboard.NoteChange{NoteText: long})
	b.is(err, boards.ErrNote)
	_, err = b.PutNote(t.Context(), b.ada, b.board, "none", teamboard.NoteChange{})
	b.is(err, boards.ErrInvalid)
	err = nil
	for range 5_001 {
		b.ok(err)
		_, err = b.PutNote(t.Context(), b.ada, b.board, uuid.NewString(), teamboard.NoteChange{})
	}
	b.is(err, boards.ErrTooMany)
}
