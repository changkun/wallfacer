// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"errors"
	"time"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/notes"
	"latere.ai/x/wallfacer/internal/speech"
)

// SetSpeech sets what the person chose to write down what is said. Without
// it, sound is kept as it is. What was recorded before anything was chosen is written down
// as soon as something is.
func (a *App) SetSpeech(c *speech.Choice) {
	a.speech = c
	c.OnChange(func() { a.eachBoard((*Board).hearKept) })
}

// speechChosen reports whether something is chosen that writes down what is said.
func (a *App) speechChosen() bool {
	if a.speech == nil {
		return false
	}
	s, err := a.speech.Settings()
	if err != nil {
		logger.Core.Warn("who writes down what is said is not known", "error", err)
	}
	return err == nil && s.By != speech.ByNobody
}

// FollowRecording ends a recording when no more sound comes, as after a tab that crashed.
func (b *Board) FollowRecording(id string) {
	b.GoBackground("recording", func() {
		ended, err := b.Notes().Follow(b.open, id)
		if err != nil && b.open.Err() == nil {
			logger.Core.Warn("a recording is not followed", "workspace", b.id, "note", id, "error", err)
		}
		if ended {
			b.HearSound(id)
		}
	})
}

// HearSound has the sound that waits in a note written down in the background. How it ends is
// in the note.
func (b *Board) HearSound(id string) {
	b.GoBackground("transcript", func() {
		n, err := b.writeDown(b.open, id)
		if b.open.Err() != nil {
			return // it goes on when the workspace is opened again
		}
		if err != nil {
			logger.Core.Warn("a recording was not written down", "workspace", b.id, "note", id, "error", err)
		}
		if err := b.writeUpHeard(b.open, n); err != nil {
			logger.Core.Warn("a note is not written up", "workspace", b.id, "note", id, "error", err)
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
		logger.Core.Warn("recordings that are not finished stay so", "workspace", b.id, "error", err)
	}
	for _, id := range recording {
		b.FollowRecording(id)
	}
	for _, id := range waiting {
		b.HearSound(id)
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
		logger.Core.Warn("recordings that were kept are not written down", "workspace", b.id, "error", err)
	}
	for _, id := range ids {
		if _, err := b.Notes().HearAgain(id); err != nil {
			logger.Core.Warn("a recording that was kept is not written down", "workspace", b.id, "note", id, "error", err)
			continue
		}
		b.HearSound(id)
	}
}

// soundCheck is how often it is looked for sound whose time is over.
const soundCheck = time.Hour

// DeleteDueSound deletes the sound of notes in all workspaces when its time is over, until
// ctx ends. The first time is at once, as the computer can have been off.
func (a *App) DeleteDueSound(ctx context.Context) {
	look := time.NewTicker(soundCheck)
	defer look.Stop()
	for {
		list, err := a.Workspaces.ListWorkspaces()
		errs := []error{err}
		for _, ws := range list {
			errs = append(errs, a.notesOf(ws.DataKey).DeleteDue(time.Now()))
		}
		if err := errors.Join(errs...); err != nil {
			logger.Core.Warn("sound of notes stays longer than it should", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-look.C:
		}
	}
}
