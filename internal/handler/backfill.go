// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"strconv"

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
// and all of them with 0. It returns the tasks started and the number of all
// eligible ones. A request that says a wrong limit is answered, and ok is false.
func (b *Board) runBackfillBatch(
	w http.ResponseWriter, r *http.Request,
	eligible func(store.Task) bool,
	queue func(store.Task),
) (started backfilled, total int, ok bool) {
	s := b.store

	req, ok := decodeOptionalBody[struct {
		Limit *int `json:"limit"`
	}](w, r)
	if !ok {
		return backfilled{}, 0, false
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
		return backfilled{}, 0, false
	}

	tasks := s.TasksForPrincipal(r.Context(), principalFromRequest(r), true)

	var picked []store.Task
	for _, t := range tasks {
		if eligible(t) {
			picked = append(picked, t)
		}
	}

	total = len(picked)
	if limit > 0 && len(picked) > limit {
		picked = picked[:limit]
	}

	taskIDs := make([]string, len(picked))
	for i, t := range picked {
		taskIDs[i] = t.ID.String()
		queue(t)
	}

	return backfilled{Queued: len(picked), TaskIDs: taskIDs}, total, true
}
