// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
)

// A request that cannot be stored answers 500 with the cause, and starts no
// agent. The number of saves that still succeed selects which of the writes of
// a request fails.
func TestStoreFailure_TaskChangesAnswer500(t *testing.T) {
	const update, feedback, test = "", "/feedback", "/test"
	cases := []struct {
		name   string
		status store.TaskStatus
		saves  int
		path   string
		body   string
	}{
		{"prompt", store.TaskStatusBacklog, 0, update, `{"prompt":"new"}`},
		{"criteria", store.TaskStatusBacklog, 1, update, `{"criteria":"builds"}`},
		{"sandbox", store.TaskStatusBacklog, 1, update, `{"sandbox":"claude"}`},
		{"model", store.TaskStatusBacklog, 1, update, `{"model":"m"}`},
		{"patterns", store.TaskStatusBacklog, 1, update, `{"custom_pass_patterns":["ok"]}`},
		{"schedule", store.TaskStatusBacklog, 0, update, `{"scheduled_at":"2099-01-01T00:00:00Z"}`},
		{"position", store.TaskStatusBacklog, 0, update, `{"position":3}`},
		{"dependencies", store.TaskStatusBacklog, 0, update, `{"depends_on":[]}`},
		{"tags", store.TaskStatusBacklog, 0, update, `{"tags":["a"]}`},
		{"start", store.TaskStatusBacklog, 0, update, `{"status":"in_progress"}`},
		{"cancel", store.TaskStatusBacklog, 0, update, `{"status":"cancelled"}`},
		{"budget", store.TaskStatusWaiting, 0, update, `{"max_cost_usd":1}`},
		{"retry", store.TaskStatusWaiting, 0, update, `{"status":"backlog"}`},
		{"other status", store.TaskStatusInProgress, 0, update, `{"status":"waiting"}`},
		{"archive", store.TaskStatusDone, 0, update, `{"archived":true}`},
		{"feedback: test verdict", store.TaskStatusWaiting, 0, feedback, `{"message":"go on"}`},
		{"feedback: test run flag", store.TaskStatusWaiting, 1, feedback, `{"message":"go on"}`},
		{"feedback: pending feedback", store.TaskStatusWaiting, 2, feedback, `{"message":"go on"}`},
		{"feedback: review verdict", store.TaskStatusWaiting, 3, feedback, `{"message":"go on"}`},
		{"feedback: failure count", store.TaskStatusWaiting, 4, feedback, `{"message":"go on"}`},
		{"feedback: status", store.TaskStatusWaiting, 5, feedback, `{"message":"go on"}`},
		{"test: test run flag", store.TaskStatusWaiting, 0, test, ""},
		{"test: status", store.TaskStatusWaiting, 1, test, ""},
		{"complete without session", store.TaskStatusWaiting, 0, "/done", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := newAPI(t)
			id := a.seed(t, tc.status, "")
			a.b.failSavesAfter(tc.saves)
			method := http.MethodPost
			if tc.path == update {
				method = http.MethodPatch
			}
			wantReply(t, a.do(method, taskPath(id)+tc.path, tc.body), http.StatusInternalServerError, "disk full")
			if n := a.r.started(); n != 0 {
				t.Errorf("%d agents started although the request failed", n)
			}
		})
	}
}

func TestStoreFailure_SessionTasksAnswer500(t *testing.T) {
	repo := newRepo(t)
	for path, status := range map[string]store.TaskStatus{
		"/resume": store.TaskStatusFailed,
		"/sync":   store.TaskStatusFailed,
		"/done":   store.TaskStatusWaiting,
	} {
		t.Run(path, func(t *testing.T) {
			a := newAPI(t)
			id := a.seedWith(t, status, "sess-1", repo, repo)
			a.b.failSavesAfter(0)
			wantReply(t, a.post(id, path, ""), http.StatusInternalServerError, "disk full")
			if n := a.r.started(); n != 0 {
				t.Errorf("%d runs or commits started although the request failed", n)
			}
			if _, synced := a.r.syncedWith(id); synced {
				t.Error("a sync started although the request failed")
			}
		})
	}
}

// The review verdict is cleared after the task has been resumed. Failing to
// clear it is logged and does not stop the resumed task.
func TestStoreFailure_ResumeSurvivesStaleReviewVerdict(t *testing.T) {
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusFailed, "sess-1")
	a.b.failSavesAfter(1)
	wantReply(t, a.post(id, "/resume", ""), http.StatusOK, "resumed")
	if run, _ := a.r.run(id); run.session != "sess-1" {
		t.Errorf("resumed session = %q, want sess-1", run.session)
	}
}

func TestStoreFailure_CollectionEndpointsAnswer500(t *testing.T) {
	routine := func(t *testing.T, a *api) uuid.UUID {
		t.Helper()
		task, err := a.s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{
			Prompt: "tidy", Kind: store.TaskKindRoutine, RoutineIntervalSeconds: 60, RoutineEnabled: true,
		})
		must(t, err)
		return task.ID
	}
	cases := []struct {
		name               string
		saves              int
		method, path, body string
	}{
		{"create", 0, http.MethodPost, "/api/tasks", `{"prompt":"x"}`},
		{"batch create", 0, http.MethodPost, "/api/tasks/batch", `{"tasks":[{"prompt":"x"}]}`},
		{"archive done", 0, http.MethodPost, "/api/tasks/archive-done", ""},
		{"create routine", 0, http.MethodPost, "/api/routines", `{"prompt":"x","interval_minutes":5}`},
		{"routine interval", 0, http.MethodPatch, "/api/routines/ID/schedule", `{"interval_minutes":5}`},
		{"routine enabled", 0, http.MethodPatch, "/api/routines/ID/schedule", `{"enabled":false}`},
		{"sandbox test: create", 0, http.MethodPost, "/api/env/test", `{}`},
		{"sandbox test: start", 1, http.MethodPost, "/api/env/test", `{}`},
		{"sandbox test: mark", 2, http.MethodPost, "/api/env/test", `{}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := newAPI(t)
			a.seed(t, store.TaskStatusDone, "")
			path := tc.path
			if tc.method == http.MethodPatch {
				path = "/api/routines/" + routine(t, a).String() + "/schedule"
			}
			a.b.failSavesAfter(tc.saves)
			wantReply(t, a.do(tc.method, path, tc.body), http.StatusInternalServerError, "disk full")
		})
	}
}

// Files of a task that exist but cannot be read are an error, unlike files that
// were never written.
func TestStoreFailure_UnreadableTaskFiles(t *testing.T) {
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusDone, "")
	must(t, a.s.UpdateTaskTurns(t.Context(), id, 2))
	a.b.failBlobReads()
	wantReply(t, a.get(id, "/oversight"), http.StatusInternalServerError, "failed to read oversight")
	wantReply(t, a.get(id, "/oversight?phase=test"), http.StatusInternalServerError, "failed to read test oversight")
	wantReply(t, a.get(id, "/commits"), http.StatusInternalServerError, "could not read task commit history")

	// A task whose oversight cannot be read is left out of the batch rather
	// than being generated over the unreadable file.
	wantReply(t, a.do(http.MethodPost, "/api/tasks/generate-oversight", ""), http.StatusOK, `"queued":0`)

	// A directory in place of the usage log makes it unreadable on every system.
	must(t, os.MkdirAll(filepath.Join(a.s.DataDir(), id.String(), "turn-usage.jsonl"), 0o750))
	wantReply(t, a.get(id, "/turn-usage"), http.StatusInternalServerError, "")
}

// Event writes are best effort: the change itself succeeds.
func TestStoreFailure_EventsAreBestEffort(t *testing.T) {
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusDone, "")
	a.b.failEvents()
	wantReply(t, a.patch(id, `{"archived":true}`), http.StatusOK, `"archived":true`)
	if a.hasEvent(t, id, store.EventTypeStateChange, "archived") {
		t.Error("an event is listed although it was not written")
	}
}
