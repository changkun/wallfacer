// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"strconv"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/store"
)

var failBackfillLimit = newFailure(http.StatusUnprocessableEntity, "task_backfill_limit_invalid",
	"The number of tasks has to be a whole number. Enter 0 for all of them.")

// backfilled says which tasks the work was started for.
type backfilled struct {
	Queued  int      `json:"queued"`
	TaskIDs []string `json:"task_ids"`
}

// runBackfillBatch starts queue for the tasks that eligible picks, at most as
// many as the request says in ?limit= or in "limit": 10 when it says nothing,
// and all of them with 0. The answer is what answer makes of the tasks started
// and of the number of all eligible ones.
func (h *Handler) runBackfillBatch(
	w http.ResponseWriter, r *http.Request,
	eligible func(store.Task) bool,
	queue func(store.Task),
	answer func(started backfilled, total int) any,
) {
	s, ok := h.requireStore(w, r)
	if !ok {
		return
	}

	req, ok := decodeOptionalBody[struct {
		Limit *int `json:"limit"`
	}](w, r)
	if !ok {
		return
	}
	limit := 10
	if req.Limit != nil {
		limit = *req.Limit
	}
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			n = -1
		}
		limit = n
	}
	if limit < 0 {
		fail(w, r, failBackfillLimit, nil)
		return
	}

	tasks, err := s.ListTasks(r.Context(), true)
	if err != nil {
		fail(w, r, failInternal, err)
		return
	}

	var picked []store.Task
	for _, t := range tasks {
		if eligible(t) {
			picked = append(picked, t)
		}
	}

	total := len(picked)
	if limit > 0 && len(picked) > limit {
		picked = picked[:limit]
	}

	taskIDs := make([]string, len(picked))
	for i, t := range picked {
		taskIDs[i] = t.ID.String()
		queue(t)
	}

	httpjson.Write(w, http.StatusOK, answer(backfilled{Queued: len(picked), TaskIDs: taskIDs}, total))
}
