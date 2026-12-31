// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/pkg/sse"
)

// PathID reads the id in the address of a request. It answers the request
// when it returns false.
func PathID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		fail(w, r, core.FailInvalidID, fmt.Errorf("id %q: %w", r.PathValue("id"), err))
		return uuid.Nil, false
	}
	return id, true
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
		fail(w, r, failure.NoStreaming, err)
		return nil, false
	}
	return stream, true
}

// openTextStream starts an answer in plain text that is sent piece by piece.
// It answers the request when it returns false.
func openTextStream(w http.ResponseWriter, r *http.Request) (http.Flusher, bool) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		fail(w, r, failure.NoStreaming, sse.ErrNoFlush)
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
