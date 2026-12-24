// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
)

// Before a workspace is chosen there is no store. Every endpoint that reads or
// changes tasks says so with 503 instead of failing in its own way.
func TestNoWorkspace_TaskEndpointsAnswer503(t *testing.T) {
	a := newAPIWithoutStore(t)
	task := taskPath(uuid.New())
	routine := "/api/routines/" + uuid.NewString()
	cases := []struct{ method, path, body string }{
		{http.MethodGet, "/api/tasks", ""},
		{http.MethodPost, "/api/tasks", `{"prompt":"x"}`},
		{http.MethodPost, "/api/tasks/batch", `{"tasks":[{"prompt":"x"}]}`},
		{http.MethodPost, "/api/tasks/generate-titles", ""},
		{http.MethodPost, "/api/tasks/generate-oversight", ""},
		{http.MethodGet, "/api/tasks/search?q=parser", ""},
		{http.MethodPost, "/api/tasks/archive-done", ""},
		{http.MethodGet, "/api/tasks/deleted", ""},
		{http.MethodPatch, task, `{"position":1}`},
		{http.MethodDelete, task, ""},
		{http.MethodGet, task + "/events", ""},
		{http.MethodPost, task + "/feedback", `{"message":"x"}`},
		{http.MethodPost, task + "/done", ""},
		{http.MethodPost, task + "/resume", ""},
		{http.MethodPost, task + "/sync", ""},
		{http.MethodPost, task + "/test", ""},
		{http.MethodPost, task + "/review", ""},
		{http.MethodGet, task + "/review/transcript", ""},
		{http.MethodGet, task + "/trace", ""},
		{http.MethodGet, task + "/commits", ""},
		{http.MethodGet, task + "/diff", ""},
		{http.MethodGet, task + "/pr", ""},
		{http.MethodGet, task + "/turn-usage", ""},
		{http.MethodGet, task + "/spans", ""},
		{http.MethodGet, task + "/oversight", ""},
		{http.MethodGet, "/api/debug/health", ""},
		{http.MethodGet, "/api/debug/spans", ""},
		{http.MethodGet, "/api/debug/runtime", ""},
		{http.MethodGet, "/api/usage", ""},
		{http.MethodGet, "/api/stats", ""},
		{http.MethodGet, "/api/graph", ""},
		{http.MethodPost, "/api/env/test", `{}`},
		{http.MethodGet, "/api/routines", ""},
		{http.MethodPost, "/api/routines", `{"prompt":"x","interval_minutes":5}`},
		{http.MethodPatch, routine + "/schedule", `{"enabled":true}`},
		{http.MethodPost, routine + "/trigger", ""},
	}
	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			wantReply(t, a.do(tc.method, tc.path, tc.body), http.StatusServiceUnavailable, "no workspaces configured")
		})
	}
	if n := a.r.started(); n != 0 {
		t.Errorf("%d agents started without a store", n)
	}
}

// Changing the local git state is refused as well: without a store it is
// unknown whether a task still depends on it.
func TestNoWorkspace_GitMutationsAreRefused(t *testing.T) {
	repo := newRepo(t)
	a := newAPIWithoutStore(t, repo)
	for _, path := range []string{"sync", "rebase-on-main", "checkout", "create-branch"} {
		t.Run(path, func(t *testing.T) {
			body := map[string]string{"workspace": repo}
			if path == "checkout" || path == "create-branch" {
				body["branch"] = "topic"
			}
			wantReply(t, a.do(http.MethodPost, "/api/git/"+path, toJSON(t, body)), http.StatusServiceUnavailable, "no workspaces configured")
		})
	}
	if got := git(t, repo, "branch", "--show-current"); got != "main" {
		t.Errorf("current branch = %q, want main", got)
	}
}

// Automation can be switched on before a workspace is open. It finds nothing to
// do and stays healthy.
func TestNoWorkspace_AutomationStaysHealthy(t *testing.T) {
	a := newAPIWithoutStore(t)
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
		t.Errorf("%d agents started without a store", n)
	}
}
