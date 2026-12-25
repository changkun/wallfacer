// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"github.com/google/uuid"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/store"
)

// oversightResponse wraps TaskOversight with a precomputed phase_count field
// so the card accordion can show the count without counting phases client-side.
type oversightResponse struct {
	store.TaskOversight
	PhaseCount int `json:"phase_count"`
}

var failTaskOversight = newFailure(http.StatusInternalServerError, "task_oversight_unreadable",
	"The summary of the task could not be read. The server log has the reason.")

// GetOversight returns the oversight summary for a task. The `?phase=` query
// parameter selects between the implementation-phase summary (default `impl`,
// generated asynchronously when the task transitions to waiting or done) and
// the test-phase summary (`test`, generated when a test run transitions back
// to waiting). Both phases share the same JSON envelope.
func (h *Handler) GetOversight(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	s, ok := h.requireStore(w, r)
	if !ok {
		return
	}
	if _, err := s.GetTask(r.Context(), id); err != nil {
		fail(w, r, failTaskNotFound, nil)
		return
	}

	read := s.GetOversight
	if r.URL.Query().Get("phase") == "test" {
		read = s.GetTestOversight
	}

	oversight, err := read(id)
	if err != nil {
		fail(w, r, failTaskOversight, err)
		return
	}

	httpjson.Write(w, http.StatusOK, oversightResponse{
		TaskOversight: *oversight,
		PhaseCount:    len(oversight.Phases),
	})
}

// summariesStarted says for which tasks a summary is being written.
//
//ts:export SummariesStarted
type summariesStarted struct {
	backfilled
	Total int `json:"total_without_oversight"` // before the limit
}

// GenerateMissingOversight triggers background oversight generation for completed
// tasks that do not yet have a ready oversight summary (status pending or failed).
// Only tasks in a terminal state (done, waiting, failed, cancelled) with at least
// one turn are eligible, since there must be agent activity to summarize.
func (h *Handler) GenerateMissingOversight(w http.ResponseWriter, r *http.Request) {
	s, ok := h.requireStore(w, r)
	if !ok {
		return
	}
	terminal := map[store.TaskStatus]bool{
		store.TaskStatusDone:      true,
		store.TaskStatusWaiting:   true,
		store.TaskStatusFailed:    true,
		store.TaskStatusCancelled: true,
	}
	h.runBackfillBatch(w, r,
		func(t store.Task) bool {
			if !terminal[t.Status] || t.Turns == 0 {
				return false
			}
			o, err := s.GetOversight(t.ID)
			if err != nil {
				return false
			}
			return o.Status != store.OversightStatusReady && o.Status != store.OversightStatusGenerating
		},
		func(t store.Task) { h.runner.GenerateOversightBackground(t.ID) },
		func(started backfilled, total int) any { return summariesStarted{started, total} },
	)
}
