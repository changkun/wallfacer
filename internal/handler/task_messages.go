// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"net/http"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/store"
)

var failMessageGone = failure.New(failure.Conflict, "task_message_gone",
	"This message was already sent or deleted.")

// SubmitFeedback gives a task a message of its person. A task that stands still
// goes to work on it. In any other state its agent reads it with the next turn.
func (b *Board) SubmitFeedback(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	req, ok := decodeBody[core.MessageToTask](w, r)
	if !ok {
		return
	}
	goesOn, refused := b.TellTaskFromPage(r.Context(), id, req)
	answerTold(w, r, goesOn, refused)
}

// answerTold answers a request that gave a task a message.
func answerTold(w http.ResponseWriter, r *http.Request, goesOn bool, refused *core.Refusal) {
	switch {
	case refused != nil:
		refuse(w, r, refused)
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
		fail(w, r, core.FailInvalidID, err)
		return
	}
	taken, err := b.Store.TakeBack(r.Context(), id, message)
	if err == nil {
		err = b.Store.CommentsFor(id).TakeBack(taken.Comments)
	}
	switch {
	case errors.Is(err, store.ErrMessageGone):
		fail(w, r, failMessageGone, nil)
	case err != nil:
		fail(w, r, core.FailTaskNotSaved, err)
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
		if refused := b.StopTask(r.Context(), id); refused != nil {
			refuse(w, r, refused)
			return
		}
		reply.JSON(w, http.StatusOK, statusAnswer{Status: "stopping"})
		return
	}
	task, err := b.Store.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, core.FailTaskNotFound, nil)
		return
	}
	if task.Status != store.TaskStatusInProgress {
		fail(w, r, core.FailTaskNotRunning, nil)
		return
	}
	b.Runner.StopAgents(id)
	reply.JSON(w, http.StatusOK, statusAnswer{Status: "stopping"})
}
