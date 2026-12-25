// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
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
		n, err := folder.WriteBrief(b.open, id, b.AnswerWithoutTools, work)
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
	if landings := t.Landings(); t.HasLanded() && len(landings) > 0 {
		return "has landed on " + landings[len(landings)-1].At.Local().Format(dayOf)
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
	type landed struct {
		name string
		at   time.Time
	}
	var all []landed
	for _, t := range w.store.TasksForPrincipal(w.open, w.who, true) {
		if landings := t.Landings(); t.HasLanded() && len(landings) > 0 && landings[len(landings)-1].At.After(since) {
			all = append(all, landed{t.Label(), landings[len(landings)-1].At})
		}
	}
	slices.SortFunc(all, func(a, b landed) int { return cmp.Or(b.at.Compare(a.at), cmp.Compare(a.name, b.name)) })
	names := make([]string, 0, mostTold)
	for _, l := range all[:min(len(all), mostTold)] {
		names = append(names, fmt.Sprintf("“%s”, %s", l.name, l.at.Local().Format(dayOf)))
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
