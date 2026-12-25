// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"testing"

	"latere.ai/x/wallfacer/internal/store"
)

// A request says how many tasks to work on, in its body or in its address, and
// the answer says how many that are and how many need it.
func TestBackfill_LimitIsKept(t *testing.T) {
	t.Parallel()
	for path, total := range map[string]string{
		"/api/tasks/generate-titles":    `"total_without_title":3`,
		"/api/tasks/generate-oversight": `"total_without_oversight":3`,
	} {
		t.Run(path, func(t *testing.T) {
			a := newAPI(t)
			for range 3 {
				a.seed(t, store.TaskStatusWaiting, "sess")
			}
			for _, tc := range []struct{ query, body, queued string }{
				{"", `{"limit":2}`, `"queued":2`},
				{"?limit=1", "", `"queued":1`},
				{"", `{"limit":0}`, `"queued":3`}, // no limit
				{"", "", `"queued":3`},
			} {
				rec := a.do(http.MethodPost, path+tc.query, tc.body)
				wantReply(t, rec, http.StatusOK, tc.queued)
				wantReply(t, rec, http.StatusOK, total)
			}
			for _, tc := range []struct{ query, body string }{{"?limit=many", ""}, {"?limit=-1", ""}, {"", `{"limit":-1}`}} {
				wantReply(t, a.do(http.MethodPost, path+tc.query, tc.body), http.StatusUnprocessableEntity, `"code":"task_backfill_limit_invalid"`)
			}
		})
	}
}
