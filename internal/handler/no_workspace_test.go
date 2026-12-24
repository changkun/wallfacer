// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
)

// Before a workspace is chosen there is no store. Every endpoint that reads or
// changes tasks says so with 503 instead of failing in its own way.
func TestNoWorkspace_TaskEndpointsAnswer503(t *testing.T) {
	r := newStubRunner()
	h := NewHandler(nil, r, t.TempDir(), nil, nil)
	id := uuid.New()

	cases := []struct {
		name   string
		fn     http.HandlerFunc
		target string
		body   string
	}{
		{"search", h.SearchTasks, "/?q=parser", ""},
		{"summaries", h.ListSummaries, "/", ""},
		{"list", h.ListTasks, "/", ""},
		{"create", h.CreateTask, "/", `{"prompt":"x"}`},
		{"batch create", h.BatchCreateTasks, "/", `{"tasks":[{"prompt":"x"}]}`},
		{"update", idCall(h.UpdateTask, id), "/", `{"position":1}`},
		{"delete", idCall(h.DeleteTask, id), "/", ""},
		{"list deleted", h.ListDeletedTasks, "/", ""},
		{"feedback", idCall(h.SubmitFeedback, id), "/", `{"message":"x"}`},
		{"complete", idCall(h.CompleteTask, id), "/", ""},
		{"resume", idCall(h.ResumeTask, id), "/", ""},
		{"archive done", h.ArchiveAllDone, "/", ""},
		{"test", idCall(h.TestTask, id), "/", ""},
		{"review", idCall(h.ReviewTask, id), "/", ""},
		{"review transcript", idCall(h.ReviewTranscript, id), "/", ""},
		{"sync", idCall(h.SyncTask, id), "/", ""},
		{"pull request status", idCall(h.TaskPRStatus, id), "/", ""},
		{"diff", idCall(h.TaskDiff, id), "/", ""},
		{"commits", idCall(h.TaskCommits, id), "/", ""},
		{"trace", idCall(h.TaskTrace, id), "/", ""},
		{"spans", idCall(h.GetTaskSpans, id), "/", ""},
		{"events", idCall(h.GetEvents, id), "/", ""},
		{"turn usage", idCall(h.GetTurnUsage, id), "/", ""},
		{"output", func(w http.ResponseWriter, r *http.Request) { h.ServeOutput(w, r, id, "turn-0001.json") }, "/", ""},
		{"oversight", idCall(h.GetOversight, id), "/", ""},
		{"generate oversight", h.GenerateMissingOversight, "/", ""},
		{"generate titles", h.GenerateMissingTitles, "/", ""},
		{"task board", idCall(h.TaskBoardManifest, id), "/", ""},
		{"span statistics", h.GetSpanStats, "/", ""},
		{"health", h.Health, "/", ""},
		{"runtime", h.GetRuntimeStatus, "/", ""},
		{"usage", h.GetUsageStats, "/", ""},
		{"statistics", h.GetStats, "/", ""},
		{"rebuild index", h.RebuildIndex, "/", ""},
		{"graph", h.GetGraph, "/", ""},
		{"sandbox test", h.TestSandbox, "/", `{}`},
		{"routines", h.ListRoutines, "/", ""},
		{"create routine", h.CreateRoutine, "/", `{"prompt":"x","interval_minutes":5}`},
		{"change routine", h.UpdateRoutineSchedule, "/", `{"enabled":true}`},
		{"trigger routine", h.TriggerRoutine, "/", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := serve(tc.fn, http.MethodPost, tc.target, tc.body, id.String())
			wantReply(t, rec, http.StatusServiceUnavailable, "no workspaces configured")
		})
	}
	if calls := r.RunCalls(); len(calls) != 0 {
		t.Errorf("runs started without a store: %v", calls)
	}
}

// Changing the local git state is refused as well: without a store it is
// unknown whether a task still depends on it.
func TestNoWorkspace_GitMutationsAreRefused(t *testing.T) {
	repo := setupRepo(t)
	h := NewHandler(nil, newStubRunner(), t.TempDir(), []string{repo}, nil)
	for name, fn := range map[string]http.HandlerFunc{
		"sync": h.GitSyncWorkspace, "rebase": h.GitRebaseOnMain,
		"checkout": h.GitCheckout, "create branch": h.GitCreateBranch,
	} {
		t.Run(name, func(t *testing.T) {
			body := jsonObj("workspace", repo)
			if name == "checkout" || name == "create branch" {
				body = jsonObj("workspace", repo, "branch", "topic")
			}
			wantReply(t, serve(fn, http.MethodPost, "/", body, ""), http.StatusServiceUnavailable, "no workspaces configured")
		})
	}
	if got := gitRun(t, repo, "branch", "--show-current"); got != "main" {
		t.Errorf("current branch = %q, want main", got)
	}
}

// The watchers run on a timer from the moment the server starts, so they must
// tolerate a missing store.
func TestNoWorkspace_WatchersDoNothing(t *testing.T) {
	r := newStubRunner()
	h := NewHandler(nil, r, t.TempDir(), nil, nil)
	h.autoimplement.Store(true)
	h.autotest.Store(true)
	h.autosubmit.Store(true)
	h.autosync.Store(true)
	h.reviewEnabled.Store(true)

	ctx := t.Context()
	h.tryAutoPromote(ctx)
	h.tryAutoTest(ctx)
	h.tryAutoSubmit(ctx)
	h.tryAutoReview(ctx)
	h.checkAndSyncWaitingTasks(ctx)

	if calls := r.RunCalls(); len(calls) != 0 {
		t.Errorf("runs started without a store: %v", calls)
	}
	for name, b := range h.breakers {
		if b.isOpen() {
			t.Errorf("%s stopped itself because no workspace was open", name)
		}
	}
}
