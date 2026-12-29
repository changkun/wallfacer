// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package work

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/comments"
	"latere.ai/x/wallfacer/internal/store"
)

// A Word is what the agent of a task is told.
type Word struct {
	store.Message
	// On are the comments that go with it. They get numbers that no comment of the task had
	// before.
	On    []comments.Placed
	Files []attachment.Source
	// When is a condition for whoever has looked at the task before, or nil.
	When func(*store.Task) bool
}

// Tell gives a task a message. It reports whether the task goes to work on it at once, which it
// does without asking for room: it had its place before it stopped, and automation could keep
// all of them. Otherwise its agent reads the message with the next turn. What is written to a
// part that is over goes to its lead.
func (w *Work) Tell(ctx context.Context, id uuid.UUID, word Word) (goesOn bool, err error) {
	err = w.alone(func(h held) error {
		goesOn, err = h.tell(ctx, id, word)
		return err
	})
	return goesOn, err
}

func (h held) tell(ctx context.Context, id uuid.UUID, word Word) (goesOn bool, err error) {
	task, err := h.task(ctx, id)
	if err != nil {
		return false, err
	}
	if word.When != nil && !word.When(task) {
		return false, ErrChanged
	}
	if task.IsPart() && task.Status.IsFinished() && len(word.On) == 0 { // its agent reads nothing more
		word.Text = fmt.Sprintf("About the part %q: %s", task.Part.Name, word.Text)
		return h.tell(ctx, task.Part.Lead, word)
	}
	// The comments are given first, because the agent can have answered them a moment later.
	word.Comments = comments.Ask(word.On, comments.Next(task.Comments))
	threads := h.w.ws.Tasks.CommentsFor(id)
	if err := threads.Give(word.Comments, id.String(), ""); err != nil {
		return false, err
	}
	posted, err := h.w.ws.Tasks.Post(ctx, id, word.Message, word.Files...)
	if err != nil {
		return false, errors.Join(err, threads.TakeBack(word.Comments))
	}
	if posted.Starts {
		h.goesOn(task)
	}
	return posted.Starts, nil
}

// GoOn has a task that stands still go to work on the messages that wait for it, if a condition
// holds. It needs no room, see [Work.Tell]. says is written into its history, unless it is
// empty.
func (w *Work) GoOn(ctx context.Context, id uuid.UUID, says string, when func(*store.Task) bool) error {
	return w.alone(func(h held) error { return h.goOn(ctx, id, says, when) })
}

// GoOnWithRoom is GoOn for messages that no person has written, which have to wait until one
// more agent may work.
func (w *Work) GoOnWithRoom(ctx context.Context, id uuid.UUID, when func(*store.Task) bool) error {
	return w.alone(func(h held) error {
		if err := h.room(store.TriggerFeedback); err != nil {
			return err
		}
		return h.goOn(ctx, id, "", when)
	})
}

func (h held) goOn(ctx context.Context, id uuid.UUID, says string, when func(*store.Task) bool) error {
	task, err := h.task(ctx, id)
	if err != nil {
		return err
	}
	goesOn, err := h.w.ws.Tasks.Wake(ctx, id, when)
	switch {
	case err != nil:
		return err
	case !goesOn:
		return ErrChanged
	}
	h.says(ctx, id, says)
	h.goesOn(task)
	return nil
}

// goesOn has the agent of a task begin that a message has put to work. The store has written
// that into the history.
func (h held) goesOn(before *store.Task) {
	h.w.ws.Moved(before, store.TaskStatusInProgress, store.TriggerFeedback)
	h.w.server.agents.RunBackground(before.ID)
}

// says writes a sentence into the history of a task, unless it is empty.
func (h held) says(ctx context.Context, id uuid.UUID, sentence string) {
	if sentence != "" {
		h.w.ws.Record(ctx, id, store.EventTypeSystem, map[string]string{"result": sentence})
	}
}
