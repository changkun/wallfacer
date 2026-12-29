// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"fmt"
	"time"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/notes"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/speech"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

// AtEvent does what a person planned for an event in the workspace. It does not wait for
// an agent: what the agent writes gets into the note of the event, and the person is told
// when it is there.
func (b *Board) AtEvent(ctx context.Context, s calendar.Step) error {
	switch s.Action {
	case calendar.Prepare:
		return b.prepareEvent(ctx, s.Event)
	case calendar.TakeNotes:
		return b.takeNotes(ctx, s.Event)
	case calendar.WriteUp:
		return b.writeUpEvent(ctx, s.Event)
	case calendar.StartTask:
		return b.startPlanned(ctx, s)
	}
	return fmt.Errorf("nothing is known about %q", s.Action)
}

func (b *Board) prepareEvent(ctx context.Context, e calendar.Event) error {
	n, err := b.Notes().ForEvent(e)
	if err != nil {
		return err
	}
	_, err = b.writeBrief(ctx, n.ID, func(ctx context.Context, n notes.Note) {
		text := "The brief is ready"
		if n.Brief.State != notes.Written {
			text = "The brief could not be written"
		}
		b.tellOfNote(ctx, e, n.ID, "brief", e.When(time.Now())+" · "+text)
	})
	if errors.Is(err, notes.ErrWriting) {
		return nil // the person has asked for it a moment ago
	}
	return err
}

func (b *Board) takeNotes(ctx context.Context, e calendar.Event) error {
	n, err := b.Notes().ForEvent(e)
	if err != nil {
		return err
	}
	b.tellOfNote(ctx, e, n.ID, "", e.When(time.Now())+" · Open its note")
	return nil
}

// writeUpEvent has the note of an event written up. While the event is still recorded or
// its sound is written down, [Board.writeUpHeard] does it later. When that has already told
// the person what became of the sound, there is nothing to add.
func (b *Board) writeUpEvent(ctx context.Context, e calendar.Event) error {
	n, err := b.Notes().ForEvent(e)
	if err != nil {
		return err
	}
	told := n.WriteUp.State == notes.Planned && n.Sound.State == notes.SoundFailed && n.Sound.Problem != speech.Nobody
	if n, err = b.Notes().Plan(n.ID); err != nil || told || n.Sound.Busy() {
		return err
	}
	return b.writeUpPlanned(ctx, n)
}

// writeUpHeard writes a note up that has waited for its sound, when nothing more comes
// from that: it is in the transcript, or the note says why not. n is the note as it was
// then. A write-up that is planned later is the matter of [Board.writeUpEvent].
//
// A note without an event waits on until its sound is in the transcript, and so does every
// one while nothing is set up that writes sound down: whoever ended the recording reads in
// the note what is missing.
func (b *Board) writeUpHeard(ctx context.Context, n notes.Note) error {
	waits := n.Sound.Problem == speech.Nobody || n.Sound.State == notes.SoundFailed && n.Event == nil
	if n.WriteUp.State != notes.Planned || waits {
		return nil
	}
	return b.writeUpPlanned(ctx, n)
}

// writeUpPlanned writes a note up, unless nobody has written anything or it was done by
// hand, and tells of that when the note is of an event. When all there could be is in sound
// that was not written down, the person has to know, and the plan stays for when it is.
func (b *Board) writeUpPlanned(ctx context.Context, n notes.Note) error {
	tell := func(ctx context.Context, n notes.Note, text string) {
		if n.Event != nil {
			b.tellOfNote(ctx, *n.Event, n.ID, "", text)
		}
	}
	_, err := b.writeUp(ctx, n.ID, func(ctx context.Context, n notes.Note) { tell(ctx, n, writtenUp(n)) })
	switch {
	case errors.Is(err, notes.ErrEmpty) && n.Sound.State == notes.NoSound:
		return b.Notes().Unplan(n.ID)
	case errors.Is(err, notes.ErrEmpty):
		tell(ctx, n, "The recording is not written down")
		return nil
	case errors.Is(err, notes.ErrWriting), errors.Is(err, notes.ErrWritten):
		return nil
	}
	return err
}

// writtenUp says how a write-up ended.
func writtenUp(n notes.Note) string {
	if n.WriteUp.State == notes.Failed {
		return "The note could not be written up"
	}
	open := 0
	for _, p := range n.Proposals {
		if p.Open() {
			open++
		}
	}
	if open == 0 {
		return "The note is written up"
	}
	return "The note is written up, with " + proposals(open)
}

// startPlanned makes the task of a plan. Its date is now, so it starts as soon as there
// is room. Its agent gets the prompt of the person alone, because the title and the text
// of an event can be from somebody else.
func (b *Board) startPlanned(ctx context.Context, s calendar.Step) error {
	owner, e := b.record(), s.Event
	task, err := b.createOne(ctx, store.TriggerUser, work.Wait, store.TaskCreateOptions{
		Prompt: s.Plan.Task, ScheduledAt: new(time.Now()), CreatedBy: owner.CreatedBy, OrgID: owner.OrgID,
		FromEvent: &store.EventOrigin{Calendar: e.Calendar, UID: e.UID, Start: e.Start, AllDay: e.AllDay, Title: e.Title},
	})
	if err != nil {
		return err
	}
	b.insertEventOrLog(ctx, b.store, task.ID, store.EventTypeSystem, map[string]string{
		"result": "Created from the event “" + e.Label() + "”.",
	})
	return nil
}

// tellOfNote tells the person of the note of an event. tab is the one that is shown, or
// empty for the note itself.
func (b *Board) tellOfNote(ctx context.Context, e calendar.Event, note, tab, text string) {
	if b.crier == nil {
		return
	}
	path := "/notes/" + note
	if tab != "" {
		path += "?tab=" + tab
	}
	b.crier(ctx, notice.Notice{Title: e.Label(), Text: text, Path: path, Workspace: b.id, Call: e.Call})
}
