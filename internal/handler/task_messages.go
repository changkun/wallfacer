// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/comments"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

var (
	failMessageEmpty = newFailure(http.StatusBadRequest, "task_feedback_empty",
		"Enter a message.")
	failTaskReadsNothing = newFailure(http.StatusConflict, "task_reads_no_messages",
		"This task does not accept messages. Retry it, or create another task.")
	failMessageGone = newFailure(http.StatusConflict, "task_message_gone",
		"This message was already sent or deleted.")
	// failTaskNotRunning is a task whose agent does not work now.
	failTaskNotRunning = newFailure(http.StatusConflict, "task_not_running",
		"This is only possible while the agent is working.")
)

// SubmitFeedback gives a task a message of its person. A task that stands still
// goes to work on it. In any other state its agent reads it with the next turn.
func (b *Board) SubmitFeedback(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	req, ok := decodeBody[messageToTask](w, r)
	if !ok {
		return
	}
	goesOn, refused := b.tellFromPage(r.Context(), id, req)
	answerTold(w, r, goesOn, refused)
}

// messageToTask is what a person sends to the agent of a task from its page.
type messageToTask struct {
	Message string      `json:"message"`
	Files   []uuid.UUID `json:"files"` // those that wait
	// Comments are the threads on the changes of the task that go with the message.
	Comments []string `json:"comments"`
}

// tellFromPage gives a task a message of its person, and reports whether its agent goes to work
// on it now.
func (b *Board) tellFromPage(ctx context.Context, id uuid.UUID, message *messageToTask) (goesOn bool, refused *refusal) {
	empty := strings.TrimSpace(message.Message) == ""
	if empty && len(message.Files) == 0 && len(message.Comments) == 0 {
		return false, &refusal{failure: failMessageEmpty}
	}
	files, refused := b.chosenFiles(message.Files, "", nil)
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
		return false, &refusal{failure: failCommentSent}
	}
	return b.tell(ctx, id, work.Word{Text: message.Message, On: on, Files: files})
}

// tell gives a task a message of its person, and reports whether its agent goes to work on it now.
func (b *Board) tell(ctx context.Context, id uuid.UUID, word work.Word) (goesOn bool, refused *refusal) {
	word.From = store.Sender{Kind: store.FromPerson}
	goesOn, err := b.work.Tell(ctx, id, word)
	return goesOn, workRefusal(err, failTaskNotStopped)
}

// openOnChanges returns those comments on the changes of a task that its agent was not given
// yet. Git is asked where they are.
func (b *Board) openOnChanges(ctx context.Context, id uuid.UUID, threads []string) ([]comments.Placed, *refusal) {
	task, err := b.store.GetTask(ctx, id)
	if err != nil {
		return nil, &refusal{failure: failTaskNotFound}
	}
	open, err := b.onChanges(ctx, task).open(threads)
	if err != nil {
		return nil, &refusal{failure: failCommentsNotRead, cause: err}
	}
	return open, nil
}

// answerTold answers a request that gave a task a message.
func answerTold(w http.ResponseWriter, r *http.Request, goesOn bool, refused *refusal) {
	switch {
	case refused != nil:
		refused.answer(w, r)
	case goesOn:
		reply.JSON(w, http.StatusOK, statusAnswer{Status: "resumed"})
	default:
		reply.JSON(w, http.StatusOK, statusAnswer{Status: "waits"})
	}
}

// TakeMessageBack removes a message that the agent has not been given yet.
func (b *Board) TakeMessageBack(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	message, err := uuid.Parse(r.PathValue("message"))
	if err != nil {
		fail(w, r, failInvalidID, err)
		return
	}
	taken, err := b.store.TakeBack(r.Context(), id, message)
	if err == nil {
		err = b.store.CommentsFor(id).TakeBack(taken.Comments)
	}
	switch {
	case errors.Is(err, store.ErrMessageGone):
		fail(w, r, failMessageGone, nil)
	case err != nil:
		fail(w, r, failTaskNotSaved, err)
	default:
		reply.JSON(w, http.StatusOK, statusAnswer{Status: "ok"})
	}
}

// StopTurn ends the present turn of a task. Its agent then reads the messages that wait, and
// without any the task waits for its person. With "wait" it does so in any case, and the
// messages go to the agent when the person has it go on. See [work.Work.Stop] for a task that is
// split, and for a part.
func (b *Board) StopTurn(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	req, ok := decodeOptionalBody[struct {
		Wait bool `json:"wait"`
	}](w, r)
	if !ok {
		return
	}
	if req.Wait {
		if refused := b.stop(r.Context(), id); refused != nil {
			refused.answer(w, r)
			return
		}
		reply.JSON(w, http.StatusOK, statusAnswer{Status: "stopping"})
		return
	}
	task, err := b.store.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, failTaskNotFound, nil)
		return
	}
	if task.Status != store.TaskStatusInProgress {
		fail(w, r, failTaskNotRunning, nil)
		return
	}
	b.runner.StopAgents(id)
	reply.JSON(w, http.StatusOK, statusAnswer{Status: "stopping"})
}

// stop ends the turn of a task, which then waits for its person.
func (b *Board) stop(ctx context.Context, id uuid.UUID) *refusal {
	err := b.work.Stop(ctx, id)
	if errors.Is(err, store.ErrNotWorking) {
		return &refusal{failure: failTaskNotRunning}
	}
	return workRefusal(err, failTaskNotRunning)
}
