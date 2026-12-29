// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"bytes"
	"errors"
	"io/fs"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failTaskUsage = newFailure(http.StatusInternalServerError, "task_usage_unreadable",
		"The usage of the task could not be loaded. See the server log.")
	failTaskHistory = newFailure(http.StatusInternalServerError, "task_history_unreadable",
		"The history of the task could not be loaded. See the server log.")
	failTaskHistoryQuery = newFailure(http.StatusBadRequest, "task_history_query_invalid",
		"Invalid query: after and limit must be whole numbers, and types a list of event types.")
	failTaskOutputName = newFailure(http.StatusBadRequest, "task_output_name_invalid",
		"The name of an output cannot contain a slash or two dots.")
	failTaskOutputNotFound = newFailure(http.StatusNotFound, "task_output_not_found",
		"This output does not exist.")
	failHookOutput = newFailure(http.StatusNotFound, "hook_output_not_found",
		"This output does not exist. A later run may have replaced it.")
	failHookOutputUnread = newFailure(http.StatusInternalServerError, "hook_output_unreadable",
		"The output of the hook could not be loaded. See the server log.")
)

// GetTurnUsage returns token usage for a specific task turn.
func (b *Board) GetTurnUsage(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	s := b.store
	records, err := s.GetTurnUsages(id)
	if err != nil {
		fail(w, r, failTaskUsage, err)
		return
	}
	reply.JSON(w, http.StatusOK, records)
}

// eventsPageResponse is a part of the history of a task, or all of it.
//
//ts:export TaskEventsPage
type eventsPageResponse struct {
	Events        []store.TaskEvent `json:"events"`
	NextAfter     int64             `json:"next_after"`
	HasMore       bool              `json:"has_more"`
	TotalFiltered int               `json:"total_filtered"`
}

// validEventTypes is the set of known event type strings for param validation.
var validEventTypes = map[string]store.EventType{
	string(store.EventTypeStateChange): store.EventTypeStateChange,
	string(store.EventTypeOutput):      store.EventTypeOutput,
	string(store.EventTypeMessage):     store.EventTypeMessage,
	string(store.EventTypeLetter):      store.EventTypeLetter,
	string(store.EventTypeError):       store.EventTypeError,
	string(store.EventTypeSystem):      store.EventTypeSystem,
	string(store.EventTypeSpanStart):   store.EventTypeSpanStart,
	string(store.EventTypeSpanEnd):     store.EventTypeSpanEnd,

	string(store.EventTypePromptRound):       store.EventTypePromptRound,
	string(store.EventTypePromptRoundRevert): store.EventTypePromptRoundRevert,
}

// GetEvents returns the event timeline for a task.
//
// Without query params, the full event list is returned as a JSON array.
//
// With any of after, limit, or types present, a paginated envelope is returned:
//
//	{"events": [...], "next_after": <int64>, "has_more": <bool>, "total_filtered": <int>}
//
// Query params:
//   - after  – exclusive event ID cursor; only events with ID > after are returned (default 0)
//   - limit  – max events per page, 1–1000 (default 200)
//   - types  – comma-separated event types to include (default: all types)
func (b *Board) GetEvents(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	q := r.URL.Query()
	s := b.store

	if !q.Has("after") && !q.Has("limit") && !q.Has("types") {
		events, err := s.GetEvents(r.Context(), id)
		if err != nil {
			fail(w, r, failTaskHistory, err)
			return
		}
		all := eventsPageResponse{Events: events, TotalFiltered: len(events)}
		if len(events) > 0 {
			all.NextAfter = events[len(events)-1].ID
		}
		reply.JSON(w, http.StatusOK, all)
		return
	}

	// Parse and validate pagination params.
	var afterID int64
	if v := q.Get("after"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			failWith(w, r, failTaskHistoryQuery, nil, map[string]any{"field": "after"})
			return
		}
		afterID = n
	}

	limit := 200 // default
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			failWith(w, r, failTaskHistoryQuery, nil, map[string]any{"field": "limit"})
			return
		}
		if n > 1000 {
			n = 1000
		}
		limit = n
	}

	var typeSet map[store.EventType]struct{}
	if v := q.Get("types"); v != "" {
		typeSet = make(map[store.EventType]struct{})
		for raw := range strings.SplitSeq(v, ",") {
			t := strings.TrimSpace(raw)
			if t == "" {
				continue
			}
			et, ok := validEventTypes[t]
			if !ok {
				failWith(w, r, failTaskHistoryQuery, nil, map[string]any{"field": "types", "value": t})
				return
			}
			typeSet[et] = struct{}{}
		}
		if len(typeSet) == 0 {
			typeSet = nil
		}
	}

	page, err := s.GetEventsPage(r.Context(), id, afterID, limit, typeSet)
	if err != nil {
		fail(w, r, failTaskHistory, err)
		return
	}

	reply.JSON(w, http.StatusOK, eventsPageResponse{
		Events:        page.Events,
		NextAfter:     page.NextAfter,
		HasMore:       page.HasMore,
		TotalFiltered: page.TotalFiltered,
	})
}

// ServeOutput serves a raw turn output file for a task.
func (b *Board) ServeOutput(w http.ResponseWriter, r *http.Request, id uuid.UUID, filename string) {
	// Validate filename to prevent path traversal.
	if strings.Contains(filename, "/") || strings.Contains(filename, "..") {
		fail(w, r, failTaskOutputName, nil)
		return
	}

	s := b.store

	data, err := s.ReadBlob(id, "outputs/"+filename)
	if err != nil {
		fail(w, r, failTaskOutputNotFound, nil)
		return
	}

	// Detect server-side truncation by checking the tail of the data.
	// A truncation_notice sentinel is appended by SaveTurnOutput when the output
	// exceeds the WALLFACER_MAX_TURN_OUTPUT_BYTES budget.
	if len(data) > 0 {
		tailSize := min(len(data), 256)
		if bytes.Contains(data[len(data)-tailSize:], []byte(`"truncation_notice"`)) {
			w.Header().Set("X-Wallfacer-Truncated", "true")
		}
	}

	switch {
	case strings.HasSuffix(filename, ".json"):
		w.Header().Set("Content-Type", "application/json")
	default:
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	}
	_, _ = w.Write(data)
}

// GetVerdict answers with what a review has found.
func (b *Board) GetVerdict(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	switch verdict, err := b.store.Verdict(r.Context(), id, r.PathValue("run")); {
	case errors.Is(err, store.ErrTaskNotFound):
		fail(w, r, failTaskNotFound, nil)
	case errors.Is(err, store.ErrHookRunNotFound), errors.Is(err, fs.ErrNotExist):
		fail(w, r, failHookOutput, err)
	case err != nil:
		fail(w, r, failHookOutputUnread, err)
	default:
		reply.JSON(w, http.StatusOK, verdict)
	}
}

// ServeHookOutput answers with what a run of a hook has printed, or follows it while it runs.
// With ?answer= it is what one of several agents has answered, by its place in the run.
func (b *Board) ServeHookOutput(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	run, answer := r.PathValue("run"), 0
	if place := r.URL.Query().Get("answer"); place != "" {
		var err error
		if answer, err = strconv.Atoi(place); err != nil {
			fail(w, r, failHookOutput, err)
			return
		}
	}
	task, err := b.store.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, failTaskNotFound, nil)
		return
	}
	if slices.ContainsFunc(task.Hooks, func(h store.HookRun) bool { return h.ID == run }) {
		if live := b.runner.HookReader(run); live != nil {
			if flusher, ok := openTextStream(w, r); ok {
				flusher.Flush()
				relayLiveChunks(r.Context(), w, flusher, live)
			}
			return
		}
	}
	printed, err := b.store.HookOutput(r.Context(), id, run, answer)
	switch {
	case errors.Is(err, store.ErrHookRunNotFound), errors.Is(err, fs.ErrNotExist):
		fail(w, r, failHookOutput, err)
	case err != nil:
		fail(w, r, failHookOutputUnread, err)
	default:
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write(printed) // whoever asked has gone
	}
}

// titlesStarted says for which tasks a title is being written.
//
//ts:export TitlesStarted
type titlesStarted struct {
	backfilled
	Total int `json:"total_without_title"` // before the limit
}

// GenerateMissingTitles triggers background title generation for untitled tasks.
func (b *Board) GenerateMissingTitles(w http.ResponseWriter, r *http.Request) {
	started, total, ok := b.runBackfillBatch(w, r,
		func(t store.Task) bool { return t.Title == "" },
		func(t store.Task) { b.runner.GenerateTitleBackground(t.ID, t.Prompt) },
	)
	if ok {
		reply.JSON(w, http.StatusOK, titlesStarted{started, total})
	}
}
