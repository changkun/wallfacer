// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"encoding/json/v2"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
)

// A request that cannot be stored answers 500 with the cause, and starts no
// agent. The number of saves that still succeed selects which of the writes of
// a request fails.
func TestStoreFailure_TaskChangesAnswer500(t *testing.T) {
	t.Parallel()
	const update, feedback, test = "", "/feedback", "/test"
	cases := []struct {
		name   string
		status store.TaskStatus
		saves  int
		path   string
		body   string
	}{
		{"prompt", store.TaskStatusBacklog, 0, update, `{"prompt":"new"}`},
		{"schedule", store.TaskStatusBacklog, 0, update, `{"scheduled_at":"2099-01-01T00:00:00Z"}`},
		{"position", store.TaskStatusBacklog, 0, update, `{"position":3}`},
		{"dependencies", store.TaskStatusBacklog, 0, update, `{"depends_on":[]}`},
		{"tags", store.TaskStatusBacklog, 0, update, `{"tags":["a"]}`},
		{"start", store.TaskStatusBacklog, 0, update, `{"status":"in_progress"}`},
		{"cancel", store.TaskStatusBacklog, 0, update, `{"status":"cancelled"}`},
		{"budget", store.TaskStatusWaiting, 0, update, `{"budget":{"cost_usd":1}}`},
		{"retry", store.TaskStatusWaiting, 0, update, `{"status":"backlog"}`},
		{"archive", store.TaskStatusDone, 0, update, `{"archived":true}`},
		{"feedback", store.TaskStatusWaiting, 0, feedback, `{"message":"go on"}`},
		{"feedback while the agent works", store.TaskStatusInProgress, 0, feedback, `{"message":"go on"}`},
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
	t.Parallel()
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
			if a.r.wasSynced(id) {
				t.Error("a sync started although the request failed")
			}
		})
	}
}

func TestStoreFailure_CollectionEndpointsAnswer500(t *testing.T) {
	t.Parallel()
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
		{"create", 0, http.MethodPost, "/tasks", `{"prompt":"x"}`},
		{"batch create", 0, http.MethodPost, "/tasks/batch", `{"tasks":[{"prompt":"x"}]}`},
		{"archive done", 0, http.MethodPost, "/tasks/archive-done", ""},
		{"create routine", 0, http.MethodPost, "/routines", `{"prompt":"x","interval_minutes":5}`},
		{"routine interval", 0, http.MethodPatch, "/routines/ID/schedule", `{"interval_minutes":5}`},
		{"routine enabled", 0, http.MethodPatch, "/routines/ID/schedule", `{"enabled":false}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := newAPI(t)
			a.seed(t, store.TaskStatusDone, "")
			path := tc.path
			if tc.method == http.MethodPatch {
				path = "/routines/" + routine(t, a).String() + "/schedule"
			}
			a.b.failSavesAfter(tc.saves)
			wantReply(t, a.do(tc.method, path, tc.body), http.StatusInternalServerError, "disk full")
		})
	}
}

// Files of a task that exist but cannot be read are an error, unlike files that
// were never written.
func TestStoreFailure_UnreadableTaskFiles(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusDone, "")
	must(t, a.s.UpdateTaskTurns(t.Context(), id, 2))
	a.b.failBlobReads()
	wantReply(t, a.get(id, "/oversight"), http.StatusInternalServerError, `"code":"task_oversight_unreadable"`)
	wantReply(t, a.get(id, "/oversight?phase=test"), http.StatusInternalServerError, `"code":"task_oversight_unreadable"`)
	wantReply(t, a.get(id, "/commits"), http.StatusInternalServerError, `"code":"task_commits_unreadable"`)

	// A task whose oversight cannot be read is left out of the batch rather
	// than being generated over the unreadable file.
	wantReply(t, a.do(http.MethodPost, "/tasks/generate-oversight", ""), http.StatusOK, `"queued":0`)

	// A directory in place of the usage log makes it unreadable on every system.
	must(t, os.MkdirAll(filepath.Join(a.s.DataDir(), id.String(), "turn-usage.jsonl"), 0o750))
	wantReply(t, a.get(id, "/turn-usage"), http.StatusInternalServerError, "")
}

// Event writes are best effort: the change itself succeeds.
func TestStoreFailure_EventsAreBestEffort(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusDone, "")
	a.b.failEvents()
	wantReply(t, a.patch(id, `{"archived":true}`), http.StatusOK, `"archived":true`)
	if a.hasEvent(t, id, store.EventTypeStateChange, "archived") {
		t.Error("an event is listed although it was not written")
	}
}

// The history of a task that cannot be read is an error, and not an empty one. The task and
// everything else of its workspace are there.
func TestStoreFailure_UnreadableHistory(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	id := a.seed(t, store.TaskStatusCancelled, "")
	must(t, a.s.UpdateTaskTitle(t.Context(), id, "Parser"))
	a.s.WaitCompaction()
	traces := filepath.Join(a.s.DataDir(), id.String(), "traces")
	must(t, os.RemoveAll(traces))
	must(t, os.WriteFile(traces, nil, 0o600)) // not a folder on any system
	must(t, a.s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusDone))

	a = a.restart(t)
	for _, of := range []string{"/events", "/events?limit=10", "/spans"} {
		wantReply(t, a.get(id, of), http.StatusInternalServerError, `"code":"task_history_unreadable"`)
	}
	wantReply(t, a.do(http.MethodGet, "/tasks", ""), http.StatusOK, "Parser")
	wantReply(t, a.do(http.MethodGet, "/debug/spans", ""), http.StatusOK, `"total_completed":1`)
}

// A task whose file is damaged is not on the board, and the workspace says where it is.
func TestStoreFailure_UnreadableTask(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	damaged := a.seed(t, store.TaskStatusBacklog, "")
	kept := a.seed(t, store.TaskStatusBacklog, "")
	folder := filepath.Join(a.s.DataDir(), damaged.String())
	must(t, os.WriteFile(filepath.Join(folder, "task.json"), nil, 0o600))

	a = a.restart(t)
	wantReply(t, a.do(http.MethodGet, "/tasks", ""), http.StatusOK, kept.String())
	var here struct {
		Unread []string `json:"unread_tasks"`
	}
	must(t, json.Unmarshal(a.do(http.MethodGet, "", "").Body.Bytes(), &here, jsonopt.Read))
	if !slices.Equal(here.Unread, []string{folder}) {
		t.Errorf("the tasks that cannot be read are in %q, want %q", here.Unread, folder)
	}
}
