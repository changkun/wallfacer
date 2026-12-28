// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notes

import (
	"encoding/json/v2"
	"errors"
	"slices"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/teamboard"
)

var (
	// ErrNotYours refuses what is up to the person who has shared a note.
	ErrNotYours = errors.New("somebody else has shared the note")
	// ErrOvertaken refuses to replace a note that was changed since it was read.
	ErrOvertaken = errors.New("the note was changed in the meantime")
)

// A Sharing says that a note is on the board of a team.
//
//ts:export NoteSharing
type Sharing struct {
	Board string `json:"board"`
	ID    string `json:"id"` // of the note there
	// From is who has shared it, by their ID on the server. It is empty for a note that was
	// shared from this folder, and set for a copy.
	From string `json:"from,omitempty"`
	// Version is the one that both sides had last, and Sum is of what the note said then.
	Version int64  `json:"version"`
	Sum     string `json:"sum"`
	// Kept is the ID of the note with what was written here, when somebody else had changed
	// this one at the same time.
	Kept string `json:"kept,omitempty"`
}

// IsCopy reports whether the note came from the board of a team.
func (n Note) IsCopy() bool { return n.Shared != nil && n.Shared.From != "" }

// Said returns what a note says, which is the part of it that can be shared.
func (n Note) Said() teamboard.NoteText {
	said, _ := teamboard.NoteText{Title: n.Title, Text: n.Text, At: n.At, People: n.People, Project: n.Project}.Cleaned() // the server says when it is too long
	return said
}

// derive works out what follows from the rest of the note.
func (n *Note) derive() {
	n.Name, n.Empty = n.name(), n.empty()
	n.Sent = n.Shared != nil && n.Shared.Sum == sumOf(n.Said())
}

func sumOf(said teamboard.NoteText) string {
	data, err := json.Marshal(said, jsonopt.Write)
	if err != nil {
		panic(err) // it has only texts and a time
	}
	return versionOf(string(data))
}

// says gives a note what others have written. It is what the files have of that afterwards.
func (n *Note) says(said teamboard.NoteText) {
	n.Title, n.Text = split(join(said.Title, said.Text))
	n.At, n.People, n.Project = said.At, said.People, said.Project
}

// OnBoard returns the notes that are on a board.
func (f Folder) OnBoard(board string) ([]Note, error) {
	changing.Lock()
	defer changing.Unlock()
	all, err := f.all()
	return slices.DeleteFunc(all, func(n Note) bool { return n.Shared == nil || n.Shared.Board != board }), err
}

// Share writes down that a board has the note as it was read, in the version of on.
func (f Folder) Share(n Note, on Sharing) (Note, error) {
	return f.change(n.ID, func(now *Note) error {
		on.Sum = sumOf(n.Said())
		now.Shared = &on
		return nil
	})
}

// Receive makes a note of one that somebody has shared on a board. me is the person here: one
// of theirs that says the same as a note on no board is that note, which they shared before
// this folder could write that down.
func (f Folder) Receive(board, me string, theirs teamboard.Note) error {
	changing.Lock()
	defer changing.Unlock()
	copied := Note{Shared: &Sharing{Board: board, ID: theirs.ID, From: theirs.SharedBy, Version: theirs.Version}}
	copied.says(theirs.NoteText)
	copied.Shared.Sum = sumOf(copied.Said())
	if theirs.SharedBy == me {
		all, err := f.all()
		if err != nil {
			return err
		}
		if i := slices.IndexFunc(all, func(n Note) bool { return n.Shared == nil && sumOf(n.Said()) == copied.Shared.Sum }); i >= 0 {
			own := all[i]
			own.Shared = copied.Shared
			own.Shared.From = ""
			return f.writeRecord(own.ID, own.Record)
		}
	}
	_, err := f.create(New{Title: copied.Title, Text: copied.Text, At: copied.At, People: copied.People, Project: copied.Project, shared: copied.Shared})
	return err
}

// myVersion follows the title of the note with what was written here.
const myVersion = " (my version)"

// Take has a note say what the others have made of it, unless it was changed since it was read
// as was. What the others do not have of this one is kept in a note of its own.
func (f Folder) Take(was Note, theirs teamboard.Note) error {
	changing.Lock()
	defer changing.Unlock()
	now, err := f.read(was.ID)
	if err != nil {
		return err
	}
	if now.Shared == nil || sumOf(now.Said()) != sumOf(was.Said()) {
		return ErrOvertaken
	}
	after := now
	after.says(theirs.NoteText)
	after.Shared = &Sharing{Board: now.Shared.Board, ID: now.Shared.ID, From: now.Shared.From, Kept: now.Shared.Kept, Version: theirs.Version, Sum: sumOf(after.Said())}
	if !now.Sent && sumOf(now.Said()) != after.Shared.Sum {
		mine, err := f.create(New{Title: now.Title + myVersion, Text: now.Text, At: now.At, People: now.People, Project: now.Project})
		if err != nil {
			return err
		}
		after.Shared.Kept = mine.ID
	}
	// The text goes first. If nothing comes after it, the next one who compares finds the same
	// text on both sides.
	if err := f.write(now.ID, textFile, join(after.Title, after.Text)); err != nil {
		return err
	}
	if err := f.writeRecord(now.ID, after.Record); err != nil {
		return err
	}
	f.renewIndex()
	return nil
}

// Release ends that a note is on a board. A copy is deleted then, unless something was written
// in it that the others do not have, and is a note of this folder in that case.
func (f Folder) Release(id string) error {
	changing.Lock()
	defer changing.Unlock()
	n, err := f.read(id)
	if err != nil {
		return err
	}
	if n.IsCopy() && n.Sent {
		return f.remove(id)
	}
	n.Shared = nil
	return f.writeRecord(id, n.Record)
}

// Keep ends that a note is on a board, too, and leaves it here as a note of this folder.
func (f Folder) Keep(id string) error {
	_, err := f.change(id, func(n *Note) error {
		n.Shared = nil
		return nil
	})
	return err
}
