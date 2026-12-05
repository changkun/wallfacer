// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"github.com/google/uuid"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/store"
)

// GetTaskSpans reads all events for a task, pairs span_start/span_end events
// by phase+label, and returns a JSON object {"spans": [...]} sorted by started_at.
// Unclosed spans are included with a zero ended_at and duration_ms=0.
func (h *Handler) GetTaskSpans(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	s, ok := h.requireStore(w)
	if !ok {
		return
	}
	if _, err := s.GetTask(r.Context(), id); err != nil {
		http.Error(w, "task not found", http.StatusNotFound)
		return
	}

	events, err := s.GetEvents(r.Context(), id)
	if err != nil {
		http.Error(w, "failed to read events", http.StatusInternalServerError)
		return
	}

	spans, _ := store.ComputeSpans(events)
	if spans == nil {
		spans = []store.SpanResult{}
	}
	httpjson.Write(w, http.StatusOK, map[string]any{"spans": spans})
}
