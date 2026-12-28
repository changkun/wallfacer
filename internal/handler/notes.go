// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"time"

	"latere.ai/x/wallfacer/internal/notes"
	"latere.ai/x/wallfacer/internal/reply"
)

var (
	failNoteNotFound = newFailure(http.StatusNotFound, "note_not_found",
		"This note does not exist or was deleted.")
	failNoteChanged = newFailure(http.StatusConflict, "note_changed",
		"The note was changed somewhere else since you opened it.")
	failNoteRecord = newFailure(http.StatusConflict, "note_record_unreadable",
		"The file note.json of this note has a mistake, so nothing but its text can be saved. Correct the file, or delete it.")
	failNotesUnreadable = newFailure(http.StatusInternalServerError, "notes_unreadable",
		"The notes could not be read. The server log has the reason.")
	failNoteNotSaved = newFailure(http.StatusInternalServerError, "note_not_saved",
		"The note could not be saved. Check the free space on the disk, then try again.")
	failNoteNotDeleted = newFailure(http.StatusInternalServerError, "note_not_deleted",
		"The note could not be deleted. The server log has the reason.")

	failTranscriptTooLong = newFailure(http.StatusUnprocessableEntity, "transcript_too_long",
		"This transcript has more than 2 MB of text. Divide it into several notes.")
	failTranscriptNotText = newFailure(http.StatusUnprocessableEntity, "transcript_not_text",
		"This is not a text. A transcript can be plain text, or a file that ends in .vtt or .srt.")
	failTranscriptEmpty = newFailure(http.StatusUnprocessableEntity, "transcript_empty",
		"Nobody says anything in this transcript.")
)

// Notes returns the notes of the workspace.
func (b *Board) Notes() notes.Folder { return b.notesOf(b.key) }

// notesOf returns the notes of the workspace whose data have this name.
func (h *Handler) notesOf(key string) notes.Folder {
	return notes.Of(filepath.Join(h.workspace.DataDir, key))
}

// tellOfNotes is what the agent of a chat is told of the notes of its project.
func (b *Board) tellOfNotes(project string) string {
	if b.record().NotesHidden {
		return ""
	}
	return b.Notes().Tell(project, "")
}

// failNote answers a request about a note that failed with err. otherwise is what a
// fault of the server is called.
func failNote(w http.ResponseWriter, r *http.Request, err error, otherwise failure) {
	if changed, ok := errors.AsType[*notes.ErrChanged](err); ok {
		failWith(w, r, failNoteChanged, nil, map[string]any{"note": changed.Now})
		return
	}
	for known, f := range map[error]failure{
		notes.ErrNotFound: failNoteNotFound, notes.ErrRecord: failNoteRecord, notes.ErrNoProposal: failProposalNotFound,
		notes.ErrTooLong: failTranscriptTooLong, notes.ErrNotText: failTranscriptNotText, notes.ErrNoWords: failTranscriptEmpty,
		notes.ErrWriting: failNoteWriting, notes.ErrWritten: failNoteWritten, notes.ErrEmpty: failNoteEmpty,
		notes.ErrNoEvent: failNoteNoEvent, notes.ErrNotYours: failNoteOfOther,
		notes.ErrRecording: failNoteRecording, notes.ErrNotRecording: failNoteNotRecording, notes.ErrNoSound: failNoteNoSound,
		notes.ErrHeard: failNoteHeard, notes.ErrSoundPlace: failSoundPlace, notes.ErrSoundLong: failSoundTooLong, notes.ErrSoundFull: failSoundNoSpace,
	} {
		if errors.Is(err, known) {
			fail(w, r, f, err)
			return
		}
	}
	fail(w, r, otherwise, err)
}

// answerNote answers with a note, or with why there is none.
func answerNote(w http.ResponseWriter, r *http.Request, status int, n notes.Note, err error) {
	if err != nil {
		failNote(w, r, err, failNoteNotSaved)
		return
	}
	reply.JSON(w, status, n)
}

// noteList has the notes of a workspace, the latest first.
//
//ts:export NoteList
type noteList struct {
	Notes []notes.Entry `json:"notes"`
}

// ListNotes answers with the notes that have every word of q.
func (b *Board) ListNotes(w http.ResponseWriter, r *http.Request) {
	list, err := b.Notes().List(r.URL.Query().Get("q"))
	if err != nil {
		fail(w, r, failNotesUnreadable, err)
		return
	}
	reply.JSON(w, http.StatusOK, noteList{Notes: list})
}

// CreateNote makes a note, which may be empty.
func (b *Board) CreateNote(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Title      string    `json:"title,omitzero"`
		Text       string    `json:"text,omitzero"`
		At         time.Time `json:"at,omitzero"` // when it was said; now when it is left out
		Transcript string    `json:"transcript,omitzero"`
		Project    string    `json:"project,omitzero"`
	}](w, r)
	if !ok {
		return
	}
	if refused := b.checkProject(req.Project); refused != nil {
		refused.answer(w, r)
		return
	}
	n := notes.New{Title: req.Title, Text: req.Text, At: req.At, Project: req.Project}
	if req.Transcript != "" {
		var err error
		if n.Transcript, err = notes.ParseTranscript(req.Transcript); err != nil {
			failNote(w, r, err, failNoteNotSaved)
			return
		}
	}
	note, err := b.Notes().Create(n)
	answerNote(w, r, http.StatusCreated, note, err)
}

// GetNote answers with a note as its files are now.
func (b *Board) GetNote(w http.ResponseWriter, r *http.Request) {
	n, err := b.withSpecs(r.PathValue("note"))
	if err != nil {
		failNote(w, r, err, failNotesUnreadable)
		return
	}
	reply.JSON(w, http.StatusOK, n)
}

// SaveNote replaces the title and the text of a note. The answer is 409 with the note as
// it is when that is not the version that the request names.
func (b *Board) SaveNote(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Title   string `json:"title"`
		Text    string `json:"text"`
		Version string `json:"version"`
	}](w, r)
	if !ok {
		return
	}
	n, err := b.Notes().Save(r.PathValue("note"), req.Title, req.Text, req.Version)
	if err == nil && n.Shared != nil {
		b.toldOfNotes()
	}
	answerNote(w, r, http.StatusOK, n, err)
}

// DeleteNote deletes a note with its files. The tasks that came from it stay. With if=empty it
// deletes only one into which nobody has put anything, and the answer is the same.
func (b *Board) DeleteNote(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("if") == "empty" {
		if err := b.Notes().DeleteEmpty(r.PathValue("note")); err != nil {
			failNote(w, r, err, failNoteNotDeleted)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err := b.deleteNote(context.WithoutCancel(r.Context()), r.PathValue("note")); err != nil {
		failSharing(w, r, err, failNoteNotDeleted)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// noteTranscript is what was said.
//
//ts:export NoteTranscript
type noteTranscript struct {
	Lines []noteLine `json:"lines"`
}

// noteLine is something that somebody said.
//
//ts:export NoteLine
type noteLine struct {
	At      *float64 `json:"at,omitzero"` // seconds from the beginning, when they are known
	Speaker string   `json:"speaker"`
	Text    string   `json:"text"`
}

// GetNoteTranscript answers with the transcript of a note.
func (b *Board) GetNoteTranscript(w http.ResponseWriter, r *http.Request) {
	lines, err := b.Notes().Lines(r.PathValue("note"))
	if err != nil {
		failNote(w, r, err, failNotesUnreadable)
		return
	}
	answer := noteTranscript{Lines: make([]noteLine, len(lines))}
	for i, l := range lines {
		answer.Lines[i] = noteLine{Speaker: l.Speaker, Text: l.Text}
		if l.At != notes.Untimed {
			answer.Lines[i].At = new(l.At.Seconds())
		}
	}
	reply.JSON(w, http.StatusOK, answer)
}

// AddNoteTranscript puts a transcript that another program wrote behind the one that the
// note has.
func (b *Board) AddNoteTranscript(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Text string `json:"text"`
	}](w, r)
	if !ok {
		return
	}
	lines, err := notes.ParseTranscript(req.Text)
	if err != nil {
		failNote(w, r, err, failNoteNotSaved)
		return
	}
	n, err := b.Notes().AddTranscript(r.PathValue("note"), lines)
	answerNote(w, r, http.StatusOK, n, err)
}
