// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package boards

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/teamboard"
)

// A sharedNote is one that a person has shared with everybody who sees the board.
type sharedNote struct {
	ID        string    `db:"id"`
	Board     string    `db:"board"`
	Note      string    `db:"note"`
	Title     string    `db:"title"`
	Text      string    `db:"text"`
	At        time.Time `db:"at"`
	People    []string  `db:"people"`
	Project   string    `db:"project"`
	SharedBy  string    `db:"shared_by"`
	ChangedBy string    `db:"changed_by"`
	Version   int64     `db:"version"`
}

// A noteVersion is a note for whoever only wants to know whether there is a new version.
type noteVersion struct {
	Note    string `db:"note"`
	Version int64  `db:"version"`
}

func (n sharedNote) told() teamboard.Note {
	return teamboard.Note{
		ID: n.Note, Title: n.Title, Text: n.Text, At: n.At.UTC(), People: n.People, Project: n.Project,
		SharedBy: n.SharedBy, ChangedBy: n.ChangedBy, Version: n.Version,
	}
}

func noteID(board, id string) string { return board + "/" + id }

// Notes names the notes of a board.
func (b *Boards) Notes(ctx context.Context, c Caller, board string) ([]teamboard.NoteVersion, error) {
	list := []teamboard.NoteVersion{}
	err := b.view(ctx, c, func(t tx) error {
		if _, err := t.board(ctx, board); err != nil {
			return err
		}
		all, err := noteVersions.Find(ctx, t, "board", board)
		for _, n := range all {
			list = append(list, teamboard.NoteVersion{ID: n.Note, Version: n.Version})
		}
		return err
	})
	slices.SortFunc(list, func(a, b teamboard.NoteVersion) int { return strings.Compare(a.ID, b.ID) })
	return list, err
}

// Note returns a note of a board.
func (b *Boards) Note(ctx context.Context, c Caller, board, id string) (told teamboard.Note, err error) {
	err = b.view(ctx, c, func(t tx) error {
		if _, err := t.board(ctx, board); err != nil {
			return err
		}
		n, err := sharedNotes.One(ctx, t, "id", noteID(board, id))
		told = n.told()
		return err
	})
	return told, err
}

// PutNote shares a note, or changes what one says, which everybody can who sees the board. To
// share one again changes nothing, for a computer that did not hear the first answer.
func (b *Boards) PutNote(ctx context.Context, c Caller, board, id string, change teamboard.NoteChange) (told teamboard.Note, err error) {
	text, ok := change.Cleaned()
	if !ok {
		return teamboard.Note{}, ErrNote
	}
	if uuid.Validate(id) != nil {
		return teamboard.Note{}, ErrInvalid
	}
	err = b.onBoard(ctx, c, board, func(t tx, at *seenBoard) error {
		n, err := sharedNotes.One(ctx, t, "id", noteID(board, id))
		switch {
		case errors.Is(err, ErrNotFound) && change.Version == 0:
			all, err := noteVersions.Find(ctx, t, "board", board)
			if err != nil {
				return err
			}
			if len(all) >= mostNotes {
				return ErrTooMany
			}
			n = sharedNote{ID: noteID(board, id), Board: board, Note: id, SharedBy: c.Person}
		case err != nil:
			return err
		case change.Version == 0 && n.SharedBy == c.Person:
			told = n.told()
			return nil
		case change.Version != n.Version:
			return ErrOvertaken
		}
		n.Title, n.Text, n.At, n.People, n.Project = text.Title, text.Text, text.At, text.People, text.Project
		n.ChangedBy = c.Person
		n.Version++
		at.NotesAt = at.Revision
		told = n.told()
		return sharedNotes.Put(ctx, t, n)
	})
	return told, err
}

// TakeNoteBack ends that a note is shared.
func (b *Boards) TakeNoteBack(ctx context.Context, c Caller, board, id string) error {
	return b.onBoard(ctx, c, board, func(t tx, at *seenBoard) error {
		n, err := sharedNotes.One(ctx, t, "id", noteID(board, id))
		if err != nil {
			return err
		}
		lead, err := t.leadOf(ctx, board, n.Project)
		if err != nil {
			return err
		}
		if !at.may(c, teamboard.ActUnshare, teamboard.Held{teamboard.PartAuthor: n.SharedBy, teamboard.PartLead: lead}) {
			return ErrNotShared
		}
		at.NotesAt = at.Revision
		return sharedNotes.Remove(ctx, t, "id", n.ID)
	})
}
