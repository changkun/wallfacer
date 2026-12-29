// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	failures "latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/notes"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/speech"
)

var (
	failNoteRecording = newFailure(http.StatusConflict, "note_being_recorded",
		"This note is already being recorded, possibly in another window. Stop that recording first.")
	failNoteNotRecording = newFailure(http.StatusConflict, "note_not_recorded",
		"This recording has ended.")
	failNoteNoSound = newFailure(http.StatusNotFound, "note_no_sound",
		"This note no longer has a recording.")
	failNoteHeard = newFailure(http.StatusConflict, "note_heard",
		"The recording is already transcribed.")
	failSoundPlace = newFailure(http.StatusBadRequest, "sound_place_invalid",
		"This part of the recording has no valid position.")
	failSoundTooLong = newFailure(http.StatusUnprocessableEntity, "sound_too_long",
		"A note can hold 8 hours of recording. Continue in a new note.")
	failSoundNoSpace = newFailure(http.StatusInsufficientStorage, "sound_no_space",
		"The disk is full and the recording was stopped. The recording so far is kept.")
	failSoundNotSaved = newFailure(http.StatusInternalServerError, "sound_not_saved",
		"The recording could not be saved. See the server log.")
	failSoundUnreadable = newFailure(http.StatusInternalServerError, "sound_unreadable",
		"The recording could not be read. See the server log.")
)

// SetSpeech gives the handler what the person chose to write down what is said. Without
// it, sound is kept as it is. What was recorded before anything was chosen is written down
// as soon as something is.
func (h *Handler) SetSpeech(c *speech.Choice) {
	h.speech = c
	c.OnChange(func() { h.eachBoard((*Board).hearKept) })
}

// speechChosen reports whether something is chosen that writes down what is said.
func (h *Handler) speechChosen() bool {
	if h.speech == nil {
		return false
	}
	s, err := h.speech.Settings()
	if err != nil {
		logger.Handler.Warn("who writes down what is said is not known", "error", err)
	}
	return err == nil && s.By != speech.ByNobody
}

// recordingStart is a recording that has begun.
//
//ts:export NoteRecording
type recordingStart struct {
	Note      notes.Note `json:"note"`
	Recording string     `json:"recording"` // its ID, which the sound of it names
}

// RecordNote begins to record a note. The console sends the sound as it comes.
func (b *Board) RecordNote(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Call bool `json:"call"` // the others are recorded apart from the microphone
	}](w, r)
	if !ok {
		return
	}
	id := r.PathValue("note")
	n, recording, err := b.Notes().Record(id, req.Call)
	if err != nil {
		failNote(w, r, err, failSoundNotSaved)
		return
	}
	b.followRecording(id)
	reply.JSON(w, http.StatusCreated, recordingStart{Note: n, Recording: recording})
}

// AddNoteSound writes a part of one side of a recording. at says with which sample of
// the recording it begins, so a request that is sent again does no harm.
func (b *Board) AddNoteSound(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	at, err := strconv.ParseInt(q.Get("at"), 10, 64)
	if err != nil {
		fail(w, r, failSoundPlace, err)
		return
	}
	samples, ok := failures.ReadBody(w, r)
	if !ok {
		return
	}
	if err := b.Notes().AddSound(r.PathValue("note"), q.Get("recording"), notes.Side(r.PathValue("side")), at, samples); err != nil {
		failNote(w, r, err, failSoundNotSaved)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// EndNoteRecording ends a recording, and has it written down. Without an ID it is the one
// that goes on, whichever window has begun it.
func (b *Board) EndNoteRecording(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Recording string `json:"recording"`
	}](w, r)
	if !ok {
		return
	}
	n, err := b.Notes().EndRecording(r.PathValue("note"), req.Recording)
	if err == nil {
		b.hear(n.ID)
	}
	answerNote(w, r, http.StatusOK, n, err)
}

// HearNote has the sound of a note written down that was not, or not all of it.
func (b *Board) HearNote(w http.ResponseWriter, r *http.Request) {
	n, err := b.Notes().HearAgain(r.PathValue("note"))
	if err == nil {
		b.hear(n.ID)
	}
	answerNote(w, r, http.StatusAccepted, n, err)
}

// DeleteNoteSound deletes the sound of a note. Its transcript stays.
func (b *Board) DeleteNoteSound(w http.ResponseWriter, r *http.Request) {
	n, err := b.Notes().DeleteSound(r.PathValue("note"))
	answerNote(w, r, http.StatusOK, n, err)
}

// PlayNoteSound answers with the sound of a note as a WAV file, or with a part of it.
func (b *Board) PlayNoteSound(w http.ResponseWriter, r *http.Request) {
	sound, err := b.Notes().Play(r.PathValue("note"))
	if err != nil {
		failNote(w, r, err, failSoundUnreadable)
		return
	}
	defer func() { _ = sound.Close() }() // it was only read
	w.Header().Set("Content-Type", "audio/wav")
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, "", sound.At, sound)
}

// followRecording ends a recording when no more sound comes, as after a tab that crashed.
func (b *Board) followRecording(id string) {
	b.goBackground("recording", func() {
		ended, err := b.Notes().Follow(b.open, id)
		if err != nil && b.open.Err() == nil {
			logger.Handler.Warn("a recording is not followed", "workspace", b.id, "note", id, "error", err)
		}
		if ended {
			b.hear(id)
		}
	})
}

// hear has the sound that waits in a note written down in the background. How it ends is
// in the note.
func (b *Board) hear(id string) {
	b.goBackground("transcript", func() {
		n, err := b.writeDown(b.open, id)
		if b.open.Err() != nil {
			return // it goes on when the workspace is opened again
		}
		if err != nil {
			logger.Handler.Warn("a recording was not written down", "workspace", b.id, "note", id, "error", err)
		}
		if err := b.writeUpHeard(b.open, n); err != nil {
			logger.Handler.Warn("a note is not written up", "workspace", b.id, "note", id, "error", err)
		}
	})
}

// writeDown has what the person chose write down the sound of a note, once nothing else
// is being written down: a model takes all that a computer has. The note is returned as by
// [notes.Folder.Hear].
func (b *Board) writeDown(ctx context.Context, id string) (notes.Note, error) {
	select {
	case b.hearing <- struct{}{}:
		defer func() { <-b.hearing }()
	case <-ctx.Done():
		return notes.Note{}, ctx.Err()
	}
	if b.speech == nil {
		return b.Notes().NotHeard(id, speech.Nobody)
	}
	listener, hint, err := b.speech.Listener()
	if err != nil {
		why := speech.ProblemOf(err)
		if why == speech.Nobody {
			err = nil
		}
		n, saying := b.Notes().NotHeard(id, why)
		return n, errors.Join(err, saying)
	}
	settings, err := b.speech.Settings()
	if err != nil {
		n, saying := b.Notes().NotHeard(id, speech.Failed)
		return n, errors.Join(err, saying)
	}
	return b.Notes().Hear(ctx, id, listener, hint, settings.Keep)
}

// resumeSound goes on with the recordings and transcripts of a server that was stopped. A
// tab that still records has not noticed.
func (b *Board) resumeSound() {
	recording, waiting, err := b.Notes().Unfinished()
	if err != nil {
		logger.Handler.Warn("recordings that are not finished stay so", "workspace", b.id, "error", err)
	}
	for _, id := range recording {
		b.followRecording(id)
	}
	for _, id := range waiting {
		b.hear(id)
	}
	b.hearKept()
}

// hearKept has the sound written down that was only kept because nothing was set up for
// it, once something is.
func (b *Board) hearKept() {
	if b.speech == nil {
		return
	}
	if _, _, err := b.speech.Listener(); err != nil {
		return // the settings say why
	}
	ids, err := b.Notes().Unheard()
	if err != nil {
		logger.Handler.Warn("recordings that were kept are not written down", "workspace", b.id, "error", err)
	}
	for _, id := range ids {
		if _, err := b.Notes().HearAgain(id); err != nil {
			logger.Handler.Warn("a recording that was kept is not written down", "workspace", b.id, "note", id, "error", err)
			continue
		}
		b.hear(id)
	}
}

// soundCheck is how often it is looked for sound whose time is over.
const soundCheck = time.Hour

// DeleteDueSound deletes the sound of notes in all workspaces when its time is over, until
// ctx ends. The first time is at once, as the computer can have been off.
func (h *Handler) DeleteDueSound(ctx context.Context) {
	look := time.NewTicker(soundCheck)
	defer look.Stop()
	for {
		list, err := h.workspace.ListWorkspaces(nil)
		errs := []error{err}
		for _, ws := range list {
			errs = append(errs, h.notesOf(ws.DataKey).DeleteDue(time.Now()))
		}
		if err := errors.Join(errs...); err != nil {
			logger.Handler.Warn("sound of notes stays longer than it should", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-look.C:
		}
	}
}
