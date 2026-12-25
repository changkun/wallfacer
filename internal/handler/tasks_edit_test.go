// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"reflect"
	"testing"

	"latere.ai/x/wallfacer/internal/store"
)

// A change that a task cannot take any more is refused as a whole; it was
// answered with 200 and dropped.
func TestTaskEdit_RefusedOutsideTheBacklog(t *testing.T) {
	t.Parallel()
	const limits = `{"max_cost_usd":9,"max_input_tokens":9000,"timeout":90}`
	settings := []string{
		`{"prompt":"other"}`, `{"criteria":"other"}`, `{"model":"opus"}`, `{"sandbox":"claude"}`,
		`{"sandbox_by_activity":{"testing":"claude"}}`, `{"custom_pass_patterns":["ok"]}`, `{"fresh_start":true}`,
		`{"mount_worktrees":true}`, `{"scheduled_at":null}`, `{"max_cost_usd":9,"prompt":"other","tags":["late"]}`,
	}
	a := newAPI(t)
	for status, limitsStay := range map[store.TaskStatus]bool{
		store.TaskStatusWaiting: false, store.TaskStatusFailed: false,
		store.TaskStatusInProgress: true, store.TaskStatusCommitting: true,
		store.TaskStatusDone: true, store.TaskStatusCancelled: true,
	} {
		id := a.seed(t, status, "sess-1")
		before := a.task(t, id)
		refused := settings
		if limitsStay {
			refused = append(refused, limits)
		}
		for _, body := range refused {
			wantReply(t, a.patch(id, body), http.StatusConflict, "task_not_in_backlog")
		}
		if after := a.task(t, id); !reflect.DeepEqual(before, after) {
			t.Errorf("%s: a refused change left %+v, want %+v", status, after, before)
		}
		wantReply(t, a.patch(id, `{"tags":["late"]}`), http.StatusOK, "late")
	}
}

// A task that stopped at a limit goes on with a higher one.
func TestTaskEdit_RaisedLimitsHoldForTheNextRun(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	for _, status := range []store.TaskStatus{store.TaskStatusWaiting, store.TaskStatusFailed} {
		id := a.seed(t, status, "sess-1")
		wantReply(t, a.patch(id, `{"max_cost_usd":9,"max_input_tokens":9000,"timeout":90}`), http.StatusOK, "")
		wantReply(t, a.post(id, "/resume", ""), http.StatusOK, "resumed")
		if task := a.task(t, id); task.MaxCostUSD != 9 || task.MaxInputTokens != 9000 || task.Timeout != 90 {
			t.Errorf("%s: resumed with $%v, %d tokens, %d minutes, want the new limits", status, task.MaxCostUSD, task.MaxInputTokens, task.Timeout)
		}
	}
}

// What a person changes while they send a task back is the text of its retry.
func TestTaskEdit_RetryTakesANewPrompt(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusDone, "sess-1")
	wantReply(t, a.patch(id, `{"status":"backlog","model":"opus"}`), http.StatusConflict, "task_not_in_backlog")
	wantReply(t, a.patch(id, `{"status":"backlog","prompt":"other","fresh_start":true}`), http.StatusOK, "")
	if task := a.task(t, id); task.Prompt != "other" || !task.FreshStart || task.Status != store.TaskStatusBacklog {
		t.Errorf("task = %q, fresh %v, %s, want the new prompt in the backlog", task.Prompt, task.FreshStart, task.Status)
	}
	wantReply(t, a.patch(id, `{"scheduled_at":"soon"}`), http.StatusBadRequest, "task_schedule_invalid")
}
