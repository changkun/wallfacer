// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/comments"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

var (
	failMessageEmpty = failure.New(failure.Invalid, "task_feedback_empty",
		"Enter a message.")
	failTaskReadsNothing = failure.New(failure.Conflict, "task_reads_no_messages",
		"This task does not accept messages. Retry it, or create another task.")
	// FailTaskNotRunning is a task whose agent does not work now.
	FailTaskNotRunning = failure.New(failure.Conflict, "task_not_running",
		"This is only possible while the agent is working.")
)

// MessageToTask is what a person sends to the agent of a task from its page.
type MessageToTask struct {
	Message string      `json:"message"`
	Files   []uuid.UUID `json:"files"` // those that wait
	// Comments are the threads on the changes of the task that go with the message.
	Comments []string `json:"comments"`
}

// TellTaskFromPage gives a task a message of its person, and reports whether its agent goes to work
// on it now.
func (b *Board) TellTaskFromPage(ctx context.Context, id uuid.UUID, message *MessageToTask) (goesOn bool, refused *Refusal) {
	empty := strings.TrimSpace(message.Message) == ""
	if empty && len(message.Files) == 0 && len(message.Comments) == 0 {
		return false, &Refusal{Failure: failMessageEmpty}
	}
	files, refused := b.ChosenFiles(message.Files, "", nil)
	if refused != nil {
		return false, refused
	}
	var on []comments.Placed
	if len(message.Comments) > 0 {
		b.sending.Lock() // another window may send the same ones
		defer b.sending.Unlock()
		if on, refused = b.openOnChanges(ctx, id, message.Comments); refused != nil {
			return false, refused
		}
	}
	if empty && len(files) == 0 && len(on) == 0 {
		return false, &Refusal{Failure: failCommentSent}
	}
	return b.TellTask(ctx, id, work.Word{Text: message.Message, On: on, Files: files})
}

// TellTask gives a task a message of its person, and reports whether its agent goes to work on it now.
func (b *Board) TellTask(ctx context.Context, id uuid.UUID, word work.Word) (goesOn bool, refused *Refusal) {
	word.From = store.Sender{Kind: store.FromPerson}
	goesOn, err := b.Work.Tell(ctx, id, word)
	return goesOn, WorkRefusal(err, FailTaskNotStopped)
}

// openOnChanges returns those comments on the changes of a task that its agent was not given
// yet. Git is asked where they are.
func (b *Board) openOnChanges(ctx context.Context, id uuid.UUID, threads []string) ([]comments.Placed, *Refusal) {
	task, err := b.Store.GetTask(ctx, id)
	if err != nil {
		return nil, &Refusal{Failure: FailTaskNotFound}
	}
	open, err := b.CommentsOnChanges(ctx, task).open(threads)
	if err != nil {
		return nil, &Refusal{Failure: FailCommentsNotRead, Cause: err}
	}
	return open, nil
}

// StopTask ends the turn of a task, which then waits for its person.
func (b *Board) StopTask(ctx context.Context, id uuid.UUID) *Refusal {
	err := b.Work.Stop(ctx, id)
	if errors.Is(err, store.ErrNotWorking) {
		return &Refusal{Failure: FailTaskNotRunning}
	}
	return WorkRefusal(err, FailTaskNotRunning)
}
