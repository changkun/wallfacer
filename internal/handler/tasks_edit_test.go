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
	const budget = `{"budget":{"minutes":90,"cost_usd":9,"tokens":9000}}`
	settings := []string{
		`{"prompt":"other"}`, `{"criteria":"other"}`, `{"model":"opus"}`, `{"sandbox":"claude"}`,
		`{"sandbox_by_activity":{"testing":"claude"}}`, `{"custom_pass_patterns":["ok"]}`, `{"fresh_start":true}`,
		`{"mount_worktrees":true}`, `{"scheduled_at":null}`, `{"budget":{"cost_usd":9},"prompt":"other","tags":["late"]}`,
	}
	a := newAPI(t)
	for status, budgetStays := range map[store.TaskStatus]bool{
		store.TaskStatusWaiting: false, store.TaskStatusFailed: false,
		store.TaskStatusInProgress: true, store.TaskStatusCommitting: true,
		store.TaskStatusDone: true, store.TaskStatusCancelled: true,
	} {
		id := a.seed(t, status, "sess-1")
		before := a.task(t, id)
		refused := settings
		if budgetStays {
			refused = append(refused, budget)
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

// The budget of a task that waits or has failed can still be changed, and as a whole.
func TestTaskEdit_ABudgetTakesThePlaceOfTheOneBefore(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	for _, status := range []store.TaskStatus{store.TaskStatusBacklog, store.TaskStatusWaiting, store.TaskStatusFailed} {
		id := a.seed(t, status, "sess-1")
		wantReply(t, a.patch(id, `{"budget":{"minutes":90,"cost_usd":9,"tokens":9000}}`), http.StatusOK, `"budget":{"minutes":90,"cost_usd":9,"tokens":9000}`)
		wantReply(t, a.patch(id, `{"budget":{"minutes":30}}`), http.StatusOK, `"budget":{"minutes":30}`)
		wantReply(t, a.patch(id, `{"budget":{}}`), http.StatusOK, "")
		if task := a.task(t, id); task.Budget != (store.Budget{}) || task.Status != status {
			t.Errorf("%s: budget %+v of a task that is %s, want none", status, task.Budget, task.Status)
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
