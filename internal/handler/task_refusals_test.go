// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/handler"
	"latere.ai/x/wallfacer/internal/store"
)

// What cannot be done to a task in its present state is refused with a code,
// changes nothing and starts no agent.
func TestTaskAction_Refusals(t *testing.T) {
	const (
		backlog    = store.TaskStatusBacklog
		waiting    = store.TaskStatusWaiting
		failed     = store.TaskStatusFailed
		committing = store.TaskStatusCommitting
		done       = store.TaskStatusDone
	)
	a := newAPI(t)
	cases := []struct {
		status        store.TaskStatus // "" for a task that does not exist
		session       string
		request, body string
		code          int
		failure       string
	}{
		{"", "", "/feedback", `{"message":"x"}`, http.StatusNotFound, "task_not_found"},
		{waiting, "s", "/feedback", `{`, http.StatusBadRequest, "invalid_body"},
		{waiting, "s", "/feedback", `{"message":" "}`, http.StatusBadRequest, "task_feedback_empty"},
		{waiting, "s", "/feedback", `{"message":"` + strings.Repeat("x", int(handler.BodyLimitFeedback)) + `"}`, http.StatusRequestEntityTooLarge, "body_too_large"},
		{committing, "s", "/feedback", `{"message":"x"}`, http.StatusConflict, "task_not_waiting"},

		{"", "", "/done", "", http.StatusNotFound, "task_not_found"},
		{failed, "s", "/done", "", http.StatusConflict, "task_not_waiting"},

		{"", "", "/resume", "", http.StatusNotFound, "task_not_found"},
		{failed, "s", "/resume", `{`, http.StatusBadRequest, "invalid_body"},
		{done, "s", "/resume", "", http.StatusConflict, "task_not_stopped"},
		{failed, "", "/resume", "", http.StatusConflict, "task_without_session"},

		{"", "", "/test", "", http.StatusNotFound, "task_not_found"},
		{waiting, "", "/test", `{`, http.StatusBadRequest, "invalid_body"},
		{failed, "", "/test", "", http.StatusConflict, "task_not_waiting"},

		{"", "", "/review", "", http.StatusNotFound, "task_not_found"},
		{failed, "s", "/review", "", http.StatusConflict, "task_not_waiting"},
		{waiting, "", "/review", "", http.StatusConflict, "task_review_needs_session"},

		{"", "", "/sync", "", http.StatusNotFound, "task_not_found"},
		{backlog, "", "/sync", "", http.StatusConflict, "task_not_stopped"},
		{waiting, "", "/sync", "", http.StatusConflict, "task_without_worktrees"},

		{"", "", "", `{"tags":["x"]}`, http.StatusNotFound, "task_not_found"},
		{"", "", "", `{"deleted":false}`, http.StatusNotFound, "task_not_in_trash"},
		{backlog, "", "", `{"deleted":true}`, http.StatusBadRequest, "task_delete_by_change"},
		{backlog, "", "", `{"archived":true}`, http.StatusConflict, "task_not_over"},
		{backlog, "", "", `{"status":"done"}`, http.StatusConflict, "task_status_not_allowed"},
		{waiting, "s", "", `{"status":"done"}`, http.StatusConflict, "task_status_not_allowed"},
		{waiting, "s", "", `{"status":"in_progress"}`, http.StatusConflict, "task_start_needs_action"},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%s %s %s", tc.status, tc.request, tc.failure), func(t *testing.T) {
			id, method := uuid.New(), http.MethodPost
			if tc.status != "" {
				id = a.seed(t, tc.status, tc.session)
			}
			if tc.request == "" {
				method = http.MethodPatch
			}
			wantReply(t, a.do(method, taskPath(id)+tc.request, tc.body), tc.code, `"code":"`+tc.failure+`"`)
			if tc.status == "" {
				return
			}
			if got := a.task(t, id); got.Status != tc.status || got.Archived {
				t.Errorf("the task is now %s, archived %v; want it as it was, %s", got.Status, got.Archived, tc.status)
			}
		})
	}
	if a.r.started() != 0 {
		t.Error("a refused request started an agent")
	}
}
