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
		{done, "s", "/feedback", `{"message":"x"}`, http.StatusConflict, "task_reads_no_messages"},
		{cancelled, "s", "/feedback", `{"message":"x"}`, http.StatusConflict, "task_reads_no_messages"},

		{"", "", "/stop", "", http.StatusNotFound, "task_not_found"},
		{waiting, "s", "/stop", "", http.StatusConflict, "task_not_running"},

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

// A task that stopped at its limit can be resumed when the limit was raised.
// Before that it would only stop again.
func TestTaskAction_ResumeNeedsRoomInTheBudget(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, limits, raised, details string }{
		{"cost", `{"max_cost_usd":2}`, `{"max_cost_usd":4}`,
			`"details":{"cost_usd":2,"input_tokens":1000,"max_cost_usd":2,"max_input_tokens":0}`},
		{"tokens", `{"max_input_tokens":900}`, `{"max_input_tokens":1001}`,
			`"details":{"cost_usd":2,"input_tokens":1000,"max_cost_usd":0,"max_input_tokens":900}`},
		{"one of two raised", `{"max_cost_usd":1,"max_input_tokens":900}`, `{"max_cost_usd":4,"max_input_tokens":0}`,
			`"code":"task_budget_spent"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newAPI(t)
			id := a.seed(t, store.TaskStatusWaiting, "sess-1")
			must(t, a.s.AccumulateSubAgentUsage(t.Context(), id, store.SandboxActivityImplementation, store.TaskUsage{
				InputTokens: 100, CacheReadInputTokens: 850, CacheCreationTokens: 50, OutputTokens: 7, CostUSD: 2,
			}))
			wantReply(t, a.patch(id, tc.limits), http.StatusOK, "")
			wantReply(t, a.post(id, "/resume", ""), http.StatusConflict, tc.details)
			if a.r.started() != 0 {
				t.Fatal("an agent started on a task that has nothing left to spend")
			}
			wantReply(t, a.patch(id, tc.raised), http.StatusOK, "")
			wantReply(t, a.post(id, "/resume", ""), http.StatusOK, "resumed")
			if run, ok := a.r.run(id); !ok || run.session != "sess-1" {
				t.Errorf("run = %+v (%v), want one that goes on with the session", run, ok)
			}
		})
	}
}
