// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/reply"
)

// answerComments tells the page all threads as they are now, after each change to one of them.
func answerComments(w http.ResponseWriter, r *http.Request, d core.Discussion) {
	list, err := d.Shown()
	if err != nil {
		fail(w, r, core.FailCommentsNotRead, err)
		return
	}
	reply.JSON(w, http.StatusOK, list)
}

func beginComment(w http.ResponseWriter, r *http.Request, d core.Discussion) {
	if req, ok := decodeBody[core.NewComment](w, r); ok {
		answerDiscussion(w, r, d, d.BeginThread(req))
	}
}

func answerComment(w http.ResponseWriter, r *http.Request, d core.Discussion) {
	if req, ok := decodeBody[struct {
		Text string `json:"text"`
	}](w, r); ok {
		answerDiscussion(w, r, d, d.AnswerThread(r.PathValue("thread"), req.Text))
	}
}

func changeComment(w http.ResponseWriter, r *http.Request, d core.Discussion) {
	if req, ok := decodeBody[core.CommentChange](w, r); ok {
		answerDiscussion(w, r, d, d.ChangeThread(r.PathValue("thread"), req))
	}
}

func answerDiscussion(w http.ResponseWriter, r *http.Request, d core.Discussion, refused *core.Refusal) {
	if refused != nil {
		refuse(w, r, refused)
		return
	}
	answerComments(w, r, d)
}

// aboutChanges answers a request on the comments on the changes of a task.
func (b *Board) aboutChanges(w http.ResponseWriter, r *http.Request, id uuid.UUID, answer func(http.ResponseWriter, *http.Request, core.Discussion)) {
	task, err := b.Store.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, core.FailTaskNotFound, nil)
		return
	}
	answer(w, r, b.CommentsOnChanges(r.Context(), task))
}

// ListTaskComments returns the comments on what a task has changed.
func (b *Board) ListTaskComments(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	b.aboutChanges(w, r, id, answerComments)
}

// BeginTaskComment stores a comment on lines of what a task has changed.
func (b *Board) BeginTaskComment(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	b.aboutChanges(w, r, id, beginComment)
}

// AnswerTaskComment adds what a person says below a comment.
func (b *Board) AnswerTaskComment(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	b.aboutChanges(w, r, id, answerComment)
}

// ChangeTaskComment resolves a comment, or changes one that the agent does not have yet.
func (b *Board) ChangeTaskComment(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	b.aboutChanges(w, r, id, changeComment)
}
