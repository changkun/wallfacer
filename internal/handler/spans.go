// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/store"
)

// taskSpans has the spans of a task by their start.
//
//ts:export TaskSpans
type taskSpans struct {
	Spans []store.SpanResult `json:"spans"`
}

// GetTaskSpans reads all events for a task, pairs span_start/span_end events
// by phase+label, and returns a JSON object {"spans": [...]} sorted by started_at.
// Unclosed spans are included with a zero ended_at and duration_ms=0.
func (b *Board) GetTaskSpans(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	s := b.Store
	if _, err := s.GetTask(r.Context(), id); err != nil {
		fail(w, r, core.FailTaskNotFound, err)
		return
	}

	events, err := s.GetEvents(r.Context(), id)
	if err != nil {
		fail(w, r, failTaskHistory, err)
		return
	}

	spans, _ := store.ComputeSpans(events)
	if spans == nil {
		spans = []store.SpanResult{}
	}
	reply.JSON(w, http.StatusOK, taskSpans{Spans: spans})
}
