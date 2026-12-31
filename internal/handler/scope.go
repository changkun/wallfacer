// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
)

// The address of everything about a workspace starts with
// /api/o/{org}/w/{workspace}. This file is the only place that reads it.

// InWorkspace hands a request to the board of the workspace that its address
// names, and opens the board when it is not open.
func (h *Handler) InWorkspace(serve func(*Board, http.ResponseWriter, *http.Request)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ws, found := h.FindWorkspace(r.Context(), r.PathValue("workspace"))
		if !found {
			fail(w, r, failWorkspaceNotFound, nil)
			return
		}
		b, ctx, leave, err := h.Enter(r.Context(), ws.ID)
		if err != nil {
			failWorkspace(w, r, err, ws.Folders, failWorkspaceNotOpened)
			return
		}
		defer leave()
		serve(&Board{Board: b, api: h}, w, r.WithContext(ctx))
	}
}

// WithTask hands a request to the board together with the id of the task that
// its address names. It answers the request itself when the board has no such
// task, so that no route about a task has to ask.
// A part of a task can only be looked at by this, see [WithTaskOrPart].
func WithTask(serve func(*Board, http.ResponseWriter, *http.Request, uuid.UUID)) func(*Board, http.ResponseWriter, *http.Request) {
	return func(b *Board, w http.ResponseWriter, r *http.Request) {
		if id, ok := b.taskOf(w, r, r.Method == http.MethodGet); ok {
			serve(b, w, r, id)
		}
	}
}

// WithTaskOrPart is [WithTask] for a change that people can make to a part of a task too. What
// becomes of its work is otherwise up to the agent that has split the task.
func WithTaskOrPart(serve func(*Board, http.ResponseWriter, *http.Request, uuid.UUID)) func(*Board, http.ResponseWriter, *http.Request) {
	return func(b *Board, w http.ResponseWriter, r *http.Request) {
		if id, ok := b.taskOf(w, r, true); ok {
			serve(b, w, r, id)
		}
	}
}

// taskOf returns the id of the task, or of the part if that will do, which the address of a
// request names. It has answered the request when there is none.
func (b *Board) taskOf(w http.ResponseWriter, r *http.Request, orPart bool) (id uuid.UUID, ok bool) {
	id, ok = PathID(w, r)
	if !ok {
		return id, false
	}
	task, found := b.Store.FindTask(r.Context(), id)
	switch {
	case !found:
		fail(w, r, core.FailTaskNotFound, nil)
	case task.IsPart() && !orPart:
		fail(w, r, failTaskIsPart, nil)
	default:
		return id, true
	}
	return id, false
}

// WithFolder refuses a request about a workspace of which only the history is
// left: work needs a folder.
func WithFolder(serve func(*Board, http.ResponseWriter, *http.Request)) func(*Board, http.ResponseWriter, *http.Request) {
	return func(b *Board, w http.ResponseWriter, r *http.Request) {
		if len(b.Folders()) == 0 {
			fail(w, r, core.FailNoWorkspace, nil)
			return
		}
		serve(b, w, r)
	}
}

var failTaskIsPart = failure.New(failure.Conflict, "task_is_part",
	"This is only possible for the whole task.")
