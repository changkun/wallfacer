// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package desk

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/notes"
	"latere.ai/x/wallfacer/internal/teamboard"
	"latere.ai/x/wallfacer/internal/teamboard/client"
)

// NoteWritten says that the text of a note here may be another one, for the next [Desk.Sync].
func (d *Desk) NoteWritten() { d.written.Store(true) }

// ShareNote puts a note of the person on the board.
func (d *Desk) ShareNote(ctx context.Context, id string) (notes.Note, error) {
	d.step.Lock()
	defer d.step.Unlock()
	n, err := d.notes.Read(id)
	if err != nil || n.Shared != nil {
		return n, err
	}
	put, err := d.at.PutNote(ctx, d.board, uuid.NewString(), teamboard.NoteChange{NoteText: n.Said()})
	if err != nil {
		return n, err
	}
	shared, err := d.notes.Share(n, notes.Sharing{Board: d.board, ID: put.ID, Version: put.Version})
	if err != nil {
		return n, errors.Join(err, d.at.TakeNoteBack(ctx, d.board, put.ID))
	}
	return shared, nil
}

// TakeNoteBack ends that a note is on the board. Whoever has shared it keeps it, on the computer
// that they did that on and on this one.
func (d *Desk) TakeNoteBack(ctx context.Context, id string) error {
	d.step.Lock()
	defer d.step.Unlock()
	n, err := d.notes.Read(id)
	if err != nil || n.Shared == nil {
		return err
	}
	if err := d.at.TakeNoteBack(ctx, d.board, n.Shared.ID); err != nil && !client.IsRefused(err, "not_found") {
		return err
	}
	if _, view, _ := d.now(); n.Shared.From == view.You {
		return d.notes.Keep(id)
	}
	return d.notes.Release(id)
}

// loseNotes takes the notes of others away from somebody who does not see the board any more.
func (d *Desk) loseNotes() error {
	d.mu.Lock()
	lost := d.state == Gone || d.state == Left
	if lost {
		d.notesAt = 0
	}
	d.mu.Unlock()
	if !lost {
		return nil
	}
	return d.releaseNotes(notes.Note.IsCopy)
}

func (d *Desk) releaseNotes(which func(notes.Note) bool) error {
	all, err := d.notes.OnBoard(d.board)
	errs := []error{err}
	for _, n := range all {
		if which(n) {
			errs = append(errs, d.notes.Release(n.ID))
		}
	}
	return errors.Join(errs...)
}

// sameNotes has the shared notes say the same on both sides. The server names all of them only
// when one of them has changed there.
func (r *round) sameNotes(ctx context.Context) error {
	r.mu.Lock()
	news := r.told.NotesAt != r.notesAt
	r.mu.Unlock()
	if !r.written.Swap(false) && !news {
		return nil
	}
	all := false
	defer func() {
		if !all {
			r.written.Store(true)
		}
	}()
	return r.try(ctx, "notes", func() error {
		here, err := r.notes.OnBoard(r.board)
		if err != nil {
			return err
		}
		all = true
		each := func(id string, do func() error) error {
			err := r.try(ctx, "note "+id, do)
			all = all && err == nil && !r.refused["note "+id]
			return err
		}
		if !news {
			for _, n := range here {
				if err := each(n.Shared.ID, func() error { return r.sendNote(ctx, n) }); err != nil {
					return err
				}
			}
		} else if err := r.takeNotes(ctx, here, each); err != nil {
			return err
		}
		if news && all && !r.did {
			r.mu.Lock()
			r.notesAt = r.told.NotesAt
			r.changes++
			r.mu.Unlock()
			r.here.Changed()
		}
		return nil
	})
}

// sendNote gives the others what was written in a note here.
func (r *round) sendNote(ctx context.Context, n notes.Note) error {
	if n.Sent {
		return nil
	}
	r.did = true // the server has another revision, or somebody was first
	put, err := r.at.PutNote(ctx, r.board, n.Shared.ID, teamboard.NoteChange{NoteText: n.Said(), Version: n.Shared.Version})
	if client.IsRefused(err, "changed_since") || client.IsRefused(err, "not_found") {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = r.notes.Share(n, notes.Sharing{Board: r.board, ID: n.Shared.ID, From: n.Shared.From, Version: put.Version})
	return err
}

// takeNotes compares all notes. here are those of this side.
func (r *round) takeNotes(ctx context.Context, here []notes.Note, each func(id string, do func() error) error) error {
	there, err := r.at.Notes(ctx, r.board)
	if err != nil {
		return err
	}
	versions := map[string]int64{}
	for _, v := range there {
		versions[v.ID] = v.Version
	}
	for _, n := range here {
		id := n.Shared.ID
		version, shared := versions[id]
		delete(versions, id)
		if err := each(id, func() error {
			switch {
			case !shared:
				return r.notes.Release(n.ID)
			case version == n.Shared.Version:
				return r.sendNote(ctx, n)
			}
			theirs, err := r.at.Note(ctx, r.board, id)
			if err != nil {
				return err
			}
			return r.notes.Take(n, theirs)
		}); err != nil {
			return err
		}
	}
	for id := range versions {
		if err := each(id, func() error {
			theirs, err := r.at.Note(ctx, r.board, id)
			if err != nil {
				return err
			}
			return r.notes.Receive(r.board, r.me, theirs)
		}); err != nil {
			return err
		}
	}
	return nil
}
