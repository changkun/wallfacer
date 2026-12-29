// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
)

// The address of everything about a workspace starts with
// /api/o/{org}/w/{workspace}. This file is the only place that reads it.

const (
	// localOrg is the organization in the address where nobody is signed in: all
	// workspaces are those of the one person who uses the computer.
	localOrg = "local"
	// personalOrg is the organization in the address of a person who is signed in
	// and works for none.
	personalOrg = "personal"
)

// orgOf returns the organization whose workspaces a caller sees.
func orgOf(caller *workspace.Principal) string {
	switch {
	case caller == nil:
		return localOrg
	case caller.OrgID == "":
		return personalOrg
	default:
		return caller.OrgID
	}
}

// InWorkspace hands a request to the board of the workspace that its address
// names, and opens the board when it is not open. A workspace that the caller may
// not see is answered like one that does not exist, for every method, so that no
// route about a workspace has to ask. The context of the request ends when the
// workspace is deleted, and names the caller to the store, whose events and messages
// say who caused them.
func (h *Handler) InWorkspace(serve func(*Board, http.ResponseWriter, *http.Request)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ws, visible := h.visibleWorkspace(r, r.PathValue("workspace"))
		if !visible || r.PathValue("org") != orgOf(h.caller(r)) {
			fail(w, r, failWorkspaceNotFound, nil)
			return
		}
		b, leave, err := h.openBoard(ws.ID)
		if err != nil {
			failWorkspace(w, r, err, ws.Folders, failWorkspaceNotOpened)
			return
		}
		defer leave()
		ctx, end := context.WithCancel(stampEventActor(r.Context()))
		defer end()
		defer context.AfterFunc(b.open, end)() //nolint:contextcheck // the board ends the request, not the other way round
		serve(b, w, r.WithContext(ctx))
	}
}

// AtWorkspace calls do with the board of a workspace, for work that no request asked for,
// such as what was planned for an event. The board is open until do returns, and longer
// for what do began in the background.
func (h *Handler) AtWorkspace(id string, do func(*Board) error) error {
	b, leave, err := h.openBoard(id)
	if err != nil {
		return fmt.Errorf("open the workspace %s: %w", id, err)
	}
	defer leave()
	return do(b)
}

// WithTask hands a request to the board together with the id of the task that
// its address names. It answers the request itself when the board has no such
// task or the caller may not see it, so that no route about a task has to ask.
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
	// A text names a task by the beginning of its ID. That is enough to look at it, and not to change it.
	if short := r.PathValue("id"); r.Method == http.MethodGet && store.IsShortID(short) {
		task, found := b.store.FindShortID(r.Context(), principalFromRequest(r), short)
		if !found {
			fail(w, r, failTaskNotFound, nil)
		}
		return task.ID, found
	}
	id, ok = PathID(w, r)
	if !ok {
		return id, false
	}
	task, found := b.store.FindTask(r.Context(), principalFromRequest(r), id)
	switch {
	case !found:
		fail(w, r, failTaskNotFound, nil)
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
			fail(w, r, failNoWorkspace, nil)
			return
		}
		serve(b, w, r)
	}
}
