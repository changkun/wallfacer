// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/store"
)

var (
	failMessageEmpty = newFailure(http.StatusBadRequest, "task_feedback_empty",
		"The message is empty. Write what the agent should do next.")
	failTaskReadsNothing = newFailure(http.StatusConflict, "task_reads_no_messages",
		"No agent works on this task any more, so nobody would read the message. Retry the task, or create another one.")
	failMessageGone = newFailure(http.StatusConflict, "task_message_gone",
		"The agent has this message already, or it was taken back.")
	failTaskNotRunning = newFailure(http.StatusConflict, "task_not_running",
		"This works only while the agent works. Look at the present state of the task.")
)

// SubmitFeedback gives a task a message of its person. A task that stands still
// goes to work on it. In any other state its agent reads it with the next turn.
func (b *Board) SubmitFeedback(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	req, ok := decodeBody[struct {
		Message string `json:"message"`
	}](w, r)
	if !ok {
		return
	}
	if strings.TrimSpace(req.Message) == "" {
		fail(w, r, failMessageEmpty, nil)
		return
	}
	// The automatic submit changes a waiting task under the same lock. Without
	// it, a commit could remove the worktrees that the agent is to go on in.
	promoteMu.Lock()
	defer promoteMu.Unlock()
	b.say(w, r, b.store, id, req.Message)
}

// say gives a task a message of the person who asks, and answers the request.
// The caller holds promoteMu. There is no limit for how many tasks go on: the
// task had its place before it stopped, and automation could keep all of them.
func (b *Board) say(w http.ResponseWriter, r *http.Request, s *store.Store, id uuid.UUID, text string) {
	posted, err := b.post(r.Context(), s, id, store.Message{From: store.Sender{Kind: store.FromPerson}, Text: text})
	switch {
	case errors.Is(err, store.ErrTaskNotFound):
		fail(w, r, failTaskNotFound, nil)
		return
	case errors.Is(err, store.ErrTaskClosed):
		fail(w, r, failTaskReadsNothing, nil)
		return
	case err != nil:
		fail(w, r, failTaskNotSaved, err)
		return
	}
	if !posted.Starts {
		httpjson.Write(w, http.StatusOK, statusAnswer{Status: "waits"})
		return
	}
	httpjson.Write(w, http.StatusOK, statusAnswer{Status: "resumed"})
}

// post gives a task a message, and has its agent go on when the message says so.
// The caller holds promoteMu.
func (b *Board) post(ctx context.Context, s *store.Store, id uuid.UUID, m store.Message) (store.Posted, error) {
	posted, err := s.Post(ctx, id, m)
	if err == nil && posted.Starts {
		b.diffCache.invalidate(id)
		b.runner.RunBackground(id)
	}
	return posted, err
}

// TakeMessageBack removes a message that the agent has not been given yet.
func (b *Board) TakeMessageBack(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	message, err := uuid.Parse(r.PathValue("message"))
	if err != nil {
		fail(w, r, failInvalidID, err)
		return
	}
	switch err := b.store.TakeBack(r.Context(), id, message); {
	case errors.Is(err, store.ErrMessageGone):
		fail(w, r, failMessageGone, nil)
	case err != nil:
		fail(w, r, failTaskNotSaved, err)
	default:
		httpjson.Write(w, http.StatusOK, statusAnswer{Status: "ok"})
	}
}

// StopTurn ends the present turn of a task. Its agent then reads the messages
// that wait, and without any the task waits for its person.
func (b *Board) StopTurn(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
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
	httpjson.Write(w, http.StatusOK, statusAnswer{Status: "stopping"})
}
