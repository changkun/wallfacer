// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/notes"
	"latere.ai/x/wallfacer/internal/store"
)

var failNoteNoEvent = newFailure(http.StatusUnprocessableEntity, "note_no_event",
	"This note is about no event, so there is nothing to prepare.")

// OpenNoteOf answers with the note of an event, and makes one when there is none.
func (b *Board) OpenNoteOf(w http.ResponseWriter, r *http.Request, e calendar.Event) {
	n, err := b.Notes().ForEvent(e)
	answerNote(w, r, http.StatusOK, n, err)
}

// WriteNoteBrief has an agent write the brief of a note. The answer comes at once, and
// the note says how far it is.
func (b *Board) WriteNoteBrief(w http.ResponseWriter, r *http.Request) {
	n, err := b.writeBrief(r.Context(), r.PathValue("note"), nil)
	answerNote(w, r, http.StatusAccepted, n, err)
}

// writeBrief has the brief of a note written in the background, and calls done with the
// note, unless it is nil. ctx says who wants it, because the agent is told of the tasks
// that they may see.
func (b *Board) writeBrief(ctx context.Context, id string, done func(context.Context, notes.Note)) (notes.Note, error) {
	folder, work := b.Notes(), boardWork{b, principalFrom(ctx)}
	n, err := folder.BeginBrief(id)
	if err != nil {
		return n, err
	}
	b.goBackground("brief", func() {
		n, err := folder.WriteBrief(b.open, id, b.withoutTools(store.SandboxActivityNote, false), work)
		if errors.Is(err, notes.ErrNotFound) {
			return
		}
		if err != nil {
			logger.Handler.Warn("a brief was not written", "workspace", b.id, "note", id, "error", err)
		}
		if done != nil {
			done(b.open, n)
		}
	})
	return n, nil
}

// boardWork is what an agent is told of the tasks that somebody may see. It is the
// [notes.Work] of a brief.
type boardWork struct {
	*Board
	who *store.Principal
}

// dayOf is a day as it is told to an agent.
const dayOf = "2 January"

// Became says what has come of a task.
func (w boardWork) Became(taskID string) string {
	id, err := uuid.Parse(taskID)
	if err != nil {
		return ""
	}
	t, ok := w.store.FindTask(w.open, w.who, id)
	if !ok || t.DeletedAt != nil {
		return ""
	}
	return "it became the task “" + t.Label() + "”, which " + stateOf(&t.Task)
}

// stateOf says how far a task is.
func stateOf(t *store.Task) string {
	if at := lastLanding(t); !at.IsZero() {
		return "has landed on " + at.Local().Format(dayOf)
	}
	switch t.Status {
	case store.TaskStatusBacklog:
		return "has not begun"
	case store.TaskStatusInProgress:
		return "is at work"
	case store.TaskStatusWaiting:
		return "waits for this person"
	case store.TaskStatusCommitting:
		return "is accepted and about to land"
	case store.TaskStatusFailed:
		return "failed"
	case store.TaskStatusCancelled:
		return "was cancelled"
	}
	return "is done"
}

// mostTold is how many tasks an agent is told of at once.
const mostTold = 40

// Landed names the tasks that have landed since, the latest first.
func (w boardWork) Landed(since time.Time) []string {
	tasks := w.landedSince(w.open, w.who, since)
	names := make([]string, 0, mostTold)
	for _, t := range tasks[:min(len(tasks), mostTold)] {
		names = append(names, fmt.Sprintf("“%s”, %s", t.Label(), lastLanding(&t).Local().Format(dayOf)))
	}
	return names
}

// Open names the tasks that are at work or wait for the person.
func (w boardWork) Open() []string {
	var names []string
	for _, t := range w.store.TasksForPrincipal(w.open, w.who, false) {
		switch t.Status {
		case store.TaskStatusInProgress, store.TaskStatusWaiting, store.TaskStatusCommitting, store.TaskStatusFailed:
			if len(names) < mostTold && !t.IsRoutine() {
				names = append(names, "“"+t.Label()+"” "+stateOf(&t))
			}
		}
	}
	return names
}
