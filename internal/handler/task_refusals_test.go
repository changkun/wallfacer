// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/store"
)

// What cannot be done to a task in its present state is refused with a code,
// changes nothing and starts no agent.
func TestTaskAction_Refusals(t *testing.T) {
	t.Parallel()
	const (
		backlog    = store.TaskStatusBacklog
		inProgress = store.TaskStatusInProgress
		waiting    = store.TaskStatusWaiting
		failed     = store.TaskStatusFailed
		committing = store.TaskStatusCommitting
		done       = store.TaskStatusDone
		cancelled  = store.TaskStatusCancelled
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
		{waiting, "s", "/feedback", `{"message":"` + strings.Repeat("x", int(constants.BodyLimitFeedback)) + `"}`, http.StatusRequestEntityTooLarge, "body_too_large"},
		{cancelled, "s", "/feedback", `{"message":"x"}`, http.StatusConflict, "task_reads_no_messages"},

		{"", "", "/stop", "", http.StatusNotFound, "task_not_found"},
		{waiting, "s", "/stop", "", http.StatusConflict, "task_not_running"},

		{"", "", "/done", "", http.StatusNotFound, "task_not_found"},
		{failed, "s", "/done", "", http.StatusConflict, "task_not_waiting"},

		{"", "", "/resume", "", http.StatusNotFound, "task_not_found"},
		{done, "s", "/resume", "", http.StatusConflict, "task_not_stopped"},
		{failed, "", "/resume", "", http.StatusConflict, "task_without_session"},

		{"", "", "/hooks", `{"review":"one"}`, http.StatusNotFound, "task_not_found"},
		{waiting, "s", "/hooks", `{`, http.StatusBadRequest, "invalid_body"},
		{waiting, "s", "/hooks", `{}`, http.StatusUnprocessableEntity, "review_method_unknown"},
		{waiting, "s", "/hooks", `{"review":"vote"}`, http.StatusUnprocessableEntity, "review_method_unknown"},
		{failed, "s", "/hooks", `{"review":"one"}`, http.StatusConflict, "task_not_waiting"},

		{"", "", "/sync", "", http.StatusNotFound, "task_not_found"},
		{backlog, "", "/sync", "", http.StatusConflict, "task_not_stopped"},
		{waiting, "", "/sync", "", http.StatusConflict, "task_without_worktrees"},

		{"", "", "", `{"tags":["x"]}`, http.StatusNotFound, "task_not_found"},
		{"", "", "", `{"deleted":false}`, http.StatusNotFound, "task_not_found"},
		{backlog, "", "", `{"deleted":false}`, http.StatusNotFound, "task_not_in_trash"},
		{backlog, "", "", `{"deleted":true}`, http.StatusBadRequest, "task_delete_by_change"},
		{backlog, "", "", `{"archived":true}`, http.StatusConflict, "task_not_over"},
		{backlog, "", "", `{"prompt":" "}`, http.StatusBadRequest, "task_prompt_missing"},
		{backlog, "", "", `{"status":"backlog"}`, http.StatusConflict, "task_status_not_allowed"},
		{backlog, "", "", `{"status":"done"}`, http.StatusConflict, "task_status_not_allowed"},
		{waiting, "s", "", `{"status":"done"}`, http.StatusConflict, "task_status_not_allowed"},
		{waiting, "s", "", `{"status":"committing"}`, http.StatusConflict, "task_status_not_allowed"},
		{inProgress, "s", "", `{"status":"waiting"}`, http.StatusConflict, "task_status_not_allowed"},
		{inProgress, "s", "", `{"status":"backlog"}`, http.StatusConflict, "task_status_not_allowed"},
		{inProgress, "s", "", `{"status":"failed"}`, http.StatusConflict, "task_status_not_allowed"},
		{committing, "s", "", `{"status":"done"}`, http.StatusConflict, "task_status_not_allowed"},
		{waiting, "s", "", `{"status":"in_progress"}`, http.StatusConflict, "task_start_needs_action"},
		{committing, "s", "", `{"status":"cancelled"}`, http.StatusConflict, "task_not_cancellable"},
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

// A task that has used more than its budget goes on like any other.
func TestTaskAction_ResumeBeyondTheBudget(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusWaiting, "sess-1")
	must(t, a.s.AccumulateSubAgentUsage(t.Context(), id, store.SandboxActivityImplementation, store.TaskUsage{InputTokens: 1000, CostUSD: 2}))
	wantReply(t, a.patch(id, `{"budget":{"minutes":1,"cost_usd":2,"tokens":900}}`), http.StatusOK, "")
	wantReply(t, a.post(id, "/resume", ""), http.StatusOK, "resumed")
	if run, ok := a.r.run(id); !ok || run.session != "sess-1" {
		t.Errorf("run = %+v (%v), want one that goes on with the session", run, ok)
	}
}
