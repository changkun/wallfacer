// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"strconv"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/notes"
	"latere.ai/x/wallfacer/internal/reply"
)

var (
	failNoteRecording = failure.New(failure.Conflict, "note_being_recorded",
		"This note is already being recorded, possibly in another window. Stop that recording first.")
	failNoteNotRecording = failure.New(failure.Conflict, "note_not_recorded",
		"This recording has ended.")
	failNoteNoSound = failure.New(failure.NotFound, "note_no_sound",
		"This note no longer has a recording.")
	failNoteHeard = failure.New(failure.Conflict, "note_heard",
		"The recording is already transcribed.")
	failSoundPlace = failure.New(failure.Invalid, "sound_place_invalid",
		"This part of the recording has no valid position.")
	failSoundTooLong = failure.New(failure.Unprocessable, "sound_too_long",
		"A note can hold 8 hours of recording. Continue in a new note.")
	failSoundNoSpace = failure.New(failure.NoStorage, "sound_no_space",
		"The disk is full and the recording was stopped. The recording so far is kept.")
	failSoundNotSaved = failure.New(failure.Fault, "sound_not_saved",
		"The recording could not be saved. See the server log.")
	failSoundUnreadable = failure.New(failure.Fault, "sound_unreadable",
		"The recording could not be read. See the server log.")
)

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
	b.FollowRecording(id)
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
	samples, ok := failure.ReadBody(w, r)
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
		b.HearSound(n.ID)
	}
	answerNote(w, r, http.StatusOK, n, err)
}

// HearNote has the sound of a note written down that was not, or not all of it.
func (b *Board) HearNote(w http.ResponseWriter, r *http.Request) {
	n, err := b.Notes().HearAgain(r.PathValue("note"))
	if err == nil {
		b.HearSound(n.ID)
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
