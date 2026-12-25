// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/pkg/sse"
)

// Failures of the parts every request has: its address, its connection and
// the workspace it works in.
var (
	failInvalidID = newFailure(http.StatusBadRequest, "invalid_id",
		"The request does not name a task or routine. Reload the page and try again.")
	failNoStreaming = newFailure(http.StatusInternalServerError, "streaming_unsupported",
		"Live updates do not work over this connection. Reload the page to see changes.")
	failWorkspaceHidden = newFailure(http.StatusForbidden, "workspace_hidden",
		"The open workspace belongs to another account or organization. Open one of your own first.")
	failFolderNotInWorkspace = newFailure(http.StatusBadRequest, "folder_not_in_workspace",
		"This folder does not belong to the open workspace. Reload the page and try again.")
)

// PathID reads the id in the address of a request. It answers the request
// when it returns false.
func PathID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		fail(w, r, failInvalidID, fmt.Errorf("id %q: %w", r.PathValue("id"), err))
		return uuid.Nil, false
	}
	return id, true
}

// WithTask gives fn the id of the task that the address of a request names. It
// answers the request itself when there is no such task or the caller may not
// see it, so that no route about a task has to ask.
func (h *Handler) WithTask(fn func(http.ResponseWriter, *http.Request, uuid.UUID)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := PathID(w, r)
		if !ok {
			return
		}
		s, ok := h.requireStore(w, r)
		if !ok {
			return
		}
		if _, ok := s.FindTask(r.Context(), principalFromRequest(r), id); !ok {
			fail(w, r, failTaskNotFound, nil)
			return
		}
		fn(w, r, id)
	}
}

// statusAnswer says in a word what a request set off.
//
//ts:export StatusAnswer
type statusAnswer struct {
	Status string `json:"status"`
}

// openStream starts a stream of events. It answers the request when it
// returns false.
func openStream(w http.ResponseWriter, r *http.Request) (*sse.Writer, bool) {
	stream, err := sse.New(w)
	if err != nil {
		fail(w, r, failNoStreaming, err)
		return nil, false
	}
	return stream, true
}

// openTextStream starts an answer in plain text that is sent piece by piece.
// It answers the request when it returns false.
func openTextStream(w http.ResponseWriter, r *http.Request) (http.Flusher, bool) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		fail(w, r, failNoStreaming, sse.ErrNoFlush)
		return nil, false
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	return flusher, true
}

// savedResponse answers a request that stored something and has nothing else to
// tell.
//
//ts:export Saved
type savedResponse struct {
	Status string `json:"status"` // always "ok"
}
