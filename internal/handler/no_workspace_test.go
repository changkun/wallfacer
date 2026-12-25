// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
)

// A server without an open folder has a store, which may hold tasks from an
// earlier version. None of them starts, and no other is made.
func TestNoWorkspace_NothingIsMadeToWork(t *testing.T) {
	t.Parallel()
	a := newAPIWithoutWorkspace(t)
	old, err := a.s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "x", Timeout: 5})
	must(t, err)
	task := taskPath(old.ID)
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPost, "/api/tasks", `{"prompt":"x"}`},
		{http.MethodPost, "/api/tasks/batch", `{"tasks":[{"prompt":"x"}]}`},
		{http.MethodPatch, task, `{"status":"in_progress"}`},
		{http.MethodPost, task + "/feedback", `{"message":"x"}`},
		{http.MethodPost, task + "/resume", ""},
		{http.MethodPost, task + "/sync", ""},
		{http.MethodPost, task + "/test", ""},
		{http.MethodPost, task + "/review", ""},
		{http.MethodPost, "/api/routines", `{"prompt":"x","interval_minutes":5}`},
		{http.MethodPost, "/api/routines/" + uuid.NewString() + "/trigger", ""},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			wantReply(t, a.do(tc.method, tc.path, tc.body), http.StatusServiceUnavailable, `"code":"no_workspace"`)
		})
	}
	wantReply(t, a.do(http.MethodPatch, task, `{"archived":false}`), http.StatusOK, `"status":"backlog"`)
	if tasks, err := a.s.ListTasks(t.Context(), true); err != nil || len(tasks) != 1 {
		t.Errorf("the store holds %d tasks (%v), want the one from before", len(tasks), err)
	}
	if n := a.r.started(); n != 0 {
		t.Errorf("%d agents started without a folder", n)
	}
}

// Automation can be switched on before a workspace is open. It finds nothing to
// do and stays healthy.
func TestNoWorkspace_AutomationStaysHealthy(t *testing.T) {
	t.Parallel()
	a := newAPIWithoutWorkspace(t)
	rec := a.do(http.MethodPut, "/api/config", `{"autoimplement":true,"autotest":true,"autosubmit":true,"autosync":true,"review":true}`)
	wantReply(t, rec, http.StatusOK, `"autoimplement":true`)
	health := decode[struct {
		Watchers []struct {
			Name    string `json:"name"`
			Healthy bool   `json:"healthy"`
		} `json:"watcher_health"`
	}](t, a.do(http.MethodGet, "/api/config", ""))
	if len(health.Watchers) == 0 {
		t.Fatal("the configuration lists no watchers")
	}
	for _, w := range health.Watchers {
		if !w.Healthy {
			t.Errorf("%s stopped itself because no workspace was open", w.Name)
		}
	}
	if n := a.r.started(); n != 0 {
		t.Errorf("%d agents started without a folder", n)
	}
}
