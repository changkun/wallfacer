// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"path/filepath"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/notes"
)

// FailNoteNotFound is a note that is not there, or no longer.
var FailNoteNotFound = failure.New(failure.NotFound, "note_not_found",
	"This note does not exist or was deleted.")

// Notes returns the notes of the workspace.
func (b *Board) Notes() notes.Folder { return b.notesOf(b.key) }

// notesOf returns the notes of the workspace whose data have this name.
func (a *App) notesOf(key string) notes.Folder {
	return notes.Of(filepath.Join(a.Workspaces.DataDir, key))
}

// tellOfNotes is what the agent of a chat is told of the notes of its project.
func (b *Board) tellOfNotes(project string) string {
	if b.Record().NotesHidden {
		return ""
	}
	return b.Notes().Tell(project, "")
}
