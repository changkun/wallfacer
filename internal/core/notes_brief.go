// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/notes"
	"latere.ai/x/wallfacer/internal/store"
)

// WriteBrief has the brief of a note written in the background, and calls done with the
// note, unless it is nil.
func (b *Board) WriteBrief(id string, done func(context.Context, notes.Note)) (notes.Note, error) {
	folder, work := b.Notes(), boardWork{b}
	n, err := folder.BeginBrief(id)
	if err != nil {
		return n, err
	}
	b.GoBackground("brief", func() {
		n, err := folder.WriteBrief(b.open, id, b.withoutTools(atNote(n), store.SandboxActivityNote, false), work)
		if errors.Is(err, notes.ErrNotFound) {
			return
		}
		if err != nil {
			logger.Core.Warn("a brief was not written", "workspace", b.id, "note", id, "error", err)
		}
		if done != nil {
			done(b.open, n)
		}
	})
	return n, nil
}

// boardWork is what an agent is told of the tasks. It is the [notes.Work] of a brief.
type boardWork struct {
	*Board
}

// dayOf is a day as it is told to an agent.
const dayOf = "2 January"

// Became says what has come of a task.
func (w boardWork) Became(taskID string) string {
	id, err := uuid.Parse(taskID)
	if err != nil {
		return ""
	}
	t, ok := w.Store.FindTask(w.open, id)
	if !ok || t.DeletedAt != nil {
		return ""
	}
	return "it became the task “" + t.Label() + "”, which " + stateOf(&t.Task)
}

// stateOf says how far a task is.
func stateOf(t *store.Task) string {
	if at := lastLanding(t); !at.IsZero() {
		return "was merged on " + at.Local().Format(dayOf)
	}
	switch t.Status {
	case store.TaskStatusBacklog:
		return "has not begun"
	case store.TaskStatusInProgress:
		return "is at work"
	case store.TaskStatusWaiting:
		return "waits for this person"
	case store.TaskStatusCommitting:
		return "is being merged"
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
	tasks := w.landedSince(w.open, since)
	names := make([]string, 0, mostTold)
	for _, t := range tasks[:min(len(tasks), mostTold)] {
		names = append(names, fmt.Sprintf("“%s”, %s", t.Label(), lastLanding(&t).Local().Format(dayOf)))
	}
	return names
}

// Open names the tasks that are at work or wait for the person.
func (w boardWork) Open() []string {
	var names []string
	for _, t := range w.Store.ListTasks(w.open, false) {
		switch t.Status {
		case store.TaskStatusInProgress, store.TaskStatusWaiting, store.TaskStatusCommitting, store.TaskStatusFailed:
			if len(names) < mostTold && !t.IsRoutine() {
				names = append(names, "“"+t.Label()+"” "+stateOf(&t))
			}
		}
	}
	return names
}
