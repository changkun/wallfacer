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
	"latere.ai/x/wallfacer/internal/store"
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

// writeUpEvent has the note of an event written up, unless nobody has written anything
// or it was done by hand.
func (b *Board) writeUpEvent(ctx context.Context, e calendar.Event) error {
	n, err := b.Notes().ForEvent(e)
	if err != nil {
		return err
	}
	_, err = b.writeUp(ctx, n.ID, func(ctx context.Context, n notes.Note) {
		b.tellOfNote(ctx, e, n.ID, "", writtenUp(n))
	})
	if errors.Is(err, notes.ErrEmpty) || errors.Is(err, notes.ErrWriting) || errors.Is(err, notes.ErrWritten) {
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
	switch open {
	case 0:
		return "The note is written up"
	case 1:
		return "The note is written up, with 1 thing to decide"
	}
	return fmt.Sprintf("The note is written up, with %d things to decide", open)
}

// startPlanned makes the task of a plan. Its date is now, so it starts as soon as there
// is room. Its agent gets the prompt of the person alone, because the title and the text
// of an event can be from somebody else.
func (b *Board) startPlanned(ctx context.Context, s calendar.Step) error {
	owner := b.record()
	task, err := b.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
		Prompt: s.Plan.Task, ScheduledAt: new(time.Now()), CreatedBy: owner.CreatedBy, OrgID: owner.OrgID,
	})
	if err != nil {
		return err
	}
	b.afterCreate(ctx, b.store, task)
	b.insertEventOrLog(ctx, b.store, task.ID, store.EventTypeSystem, map[string]string{
		"result": "This was planned on the schedule for “" + s.Event.Label() + "”.",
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
