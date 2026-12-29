// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/comments"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failMessageEmpty = newFailure(http.StatusBadRequest, "task_feedback_empty",
		"The message is empty. Write what the agent should do next.")
	failTaskReadsNothing = newFailure(http.StatusConflict, "task_reads_no_messages",
		"No agent reads messages to this task. Retry the task if it was cancelled, or create another one.")
	failMessageGone = newFailure(http.StatusConflict, "task_message_gone",
		"The agent has this message already, or it was taken back.")
	failTaskNotRunning = newFailure(http.StatusConflict, "task_not_running",
		"This works only while the agent works. Look at the present state of the task.")
)

// SubmitFeedback gives a task a message of its person. A task that stands still
// goes to work on it. In any other state its agent reads it with the next turn.
func (b *Board) SubmitFeedback(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	req, ok := decodeBody[struct {
		Message string      `json:"message"`
		Files   []uuid.UUID `json:"files"` // those that wait
		// Comments are the threads on the changes of the task that go with the message.
		Comments []string `json:"comments"`
	}](w, r)
	if !ok {
		return
	}
	if strings.TrimSpace(req.Message) == "" && len(req.Files) == 0 && len(req.Comments) == 0 {
		fail(w, r, failMessageEmpty, nil)
		return
	}
	files, refused := b.chosenFiles(req.Files, "", nil)
	if refused != nil {
		refused.answer(w, r)
		return
	}
	var on []comments.Placed
	if len(req.Comments) > 0 {
		b.sending.Lock() // another window may send the same ones
		defer b.sending.Unlock()
		if on, refused = b.openOnChanges(r.Context(), id, req.Comments); refused != nil {
			refused.answer(w, r)
			return
		}
	}
	if strings.TrimSpace(req.Message) == "" && len(files) == 0 && len(on) == 0 {
		fail(w, r, failCommentSent, nil)
		return
	}
	// The automatic submit changes a waiting task under the same lock. Without
	// it, a commit could remove the worktrees that the agent is to go on in.
	promoteMu.Lock()
	defer promoteMu.Unlock()
	b.say(w, r, b.store, id, store.Message{From: store.Sender{Kind: store.FromPerson}, Text: req.Message}, on, files...)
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

// say gives a task a message of the person who asks, and answers the request.
// The caller holds promoteMu. There is no limit for how many tasks go on: the
// task had its place before it stopped, and automation could keep all of them.
func (b *Board) say(w http.ResponseWriter, r *http.Request, s *store.Store, id uuid.UUID, m store.Message, on []comments.Placed, files ...attachment.Source) {
	posted, err := b.post(r.Context(), s, id, m, on, files...)
	if err != nil {
		postRefusal(err).answer(w, r)
		return
	}
	if !posted.Starts {
		reply.JSON(w, http.StatusOK, statusAnswer{Status: "waits"})
		return
	}
	reply.JSON(w, http.StatusOK, statusAnswer{Status: "resumed"})
}

// postRefusal tells the person why a task did not get a message.
func postRefusal(err error) *refusal {
	switch {
	case errors.Is(err, store.ErrTaskNotFound):
		return &refusal{failure: failTaskNotFound}
	case errors.Is(err, store.ErrTaskClosed):
		return &refusal{failure: failTaskReadsNothing}
	default:
		return &refusal{failure: failTaskNotSaved, cause: err}
	}
}

// post gives a task a message with comments, which get numbers that none of its comments had
// before, and has its agent go on when the message says so. The caller holds promoteMu.
func (b *Board) post(ctx context.Context, s *store.Store, id uuid.UUID, m store.Message, on []comments.Placed, files ...attachment.Source) (store.Posted, error) {
	task, err := s.GetTask(ctx, id)
	if err != nil {
		return store.Posted{}, err
	}
	m.Comments = comments.Ask(on, comments.Next(task.Comments))
	// They are given first, because the agent can have answered them a moment later.
	threads := s.CommentsFor(id)
	if err := threads.Give(m.Comments, id.String(), ""); err != nil {
		return store.Posted{}, err
	}
	posted, err := s.Post(ctx, id, m, files...)
	if err != nil {
		return posted, errors.Join(err, threads.TakeBack(m.Comments))
	}
	if posted.Starts {
		b.wake(id)
	}
	return posted, nil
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
	reply.JSON(w, http.StatusOK, statusAnswer{Status: "stopping"})
}
