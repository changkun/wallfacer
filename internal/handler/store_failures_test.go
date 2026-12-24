// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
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
	update, feedback, test := (*Handler).UpdateTask, (*Handler).SubmitFeedback, (*Handler).TestTask
	cases := []struct {
		name   string
		status store.TaskStatus
		saves  int
		fn     taskMethod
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
		{"complete without session", store.TaskStatusWaiting, 0, (*Handler).CompleteTask, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newStubRunner()
			h, s, b := newStubHandler(t, r)
			id := seedTaskIn(t, s, tc.status, "")
			b.failSavesAfter(tc.saves)
			wantReply(t, serve(onTask(tc.fn, h, id), http.MethodPost, "/", tc.body, ""), http.StatusInternalServerError, "disk full")
			if calls := r.RunCalls(); len(calls) != 0 {
				t.Errorf("an agent was started although the request failed: %v", calls)
			}
		})
	}
}

func TestStoreFailure_SessionTasksAnswer500(t *testing.T) {
	cases := []struct {
		name   string
		status store.TaskStatus
		fn     taskMethod
	}{
		{"resume", store.TaskStatusFailed, (*Handler).ResumeTask},
		{"sync", store.TaskStatusFailed, (*Handler).SyncTask},
		{"complete", store.TaskStatusWaiting, (*Handler).CompleteTask},
	}
	repo := setupRepo(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newStubRunner()
			h, s, b := newStubHandler(t, r)
			id := seedTaskIn(t, s, tc.status, "sess-1")
			if err := s.UpdateTaskWorktrees(t.Context(), id, map[string]string{repo: repo}, "task/x"); err != nil {
				t.Fatal(err)
			}
			b.failSavesAfter(0)
			wantReply(t, serve(onTask(tc.fn, h, id), http.MethodPost, "/", "", ""), http.StatusInternalServerError, "disk full")
			if n := len(r.RunCalls()) + len(r.CommitCallsSnapshot()); n != 0 {
				t.Errorf("%d runs or commits started although the request failed", n)
			}
			if _, synced := r.syncedSessions.Load(id); synced {
				t.Error("a sync started although the request failed")
			}
		})
	}
}

// The review verdict is cleared after the task has been resumed. Failing to
// clear it is logged and does not stop the resumed task.
func TestStoreFailure_ResumeSurvivesStaleReviewVerdict(t *testing.T) {
	r := newStubRunner()
	h, s, b := newStubHandler(t, r)
	id := seedTaskIn(t, s, store.TaskStatusFailed, "sess-1")
	b.failSavesAfter(1)
	wantReply(t, serve(idCall(h.ResumeTask, id), http.MethodPost, "/", "", ""), http.StatusOK, "resumed")
	if got, _ := r.runSessions.Load(id); got != "sess-1" {
		t.Errorf("resumed session = %v, want sess-1", got)
	}
}

func TestStoreFailure_CollectionEndpointsAnswer500(t *testing.T) {
	routine := func(t *testing.T, s *store.Store) string {
		t.Helper()
		task, err := s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{
			Prompt: "tidy", Kind: store.TaskKindRoutine, RoutineIntervalSeconds: 60, RoutineEnabled: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		return task.ID.String()
	}
	done := func(t *testing.T, s *store.Store) string {
		t.Helper()
		return seedTaskIn(t, s, store.TaskStatusDone, "").String()
	}
	cases := []struct {
		name  string
		seed  func(*testing.T, *store.Store) string
		saves int
		fn    func(*Handler, http.ResponseWriter, *http.Request)
		body  string
	}{
		{"create", nil, 0, (*Handler).CreateTask, `{"prompt":"x"}`},
		{"batch create", nil, 0, (*Handler).BatchCreateTasks, `{"tasks":[{"prompt":"x"}]}`},
		{"archive done", done, 0, (*Handler).ArchiveAllDone, ""},
		{"create routine", nil, 0, (*Handler).CreateRoutine, `{"prompt":"x","interval_minutes":5}`},
		{"routine interval", routine, 0, (*Handler).UpdateRoutineSchedule, `{"interval_minutes":5}`},
		{"routine enabled", routine, 0, (*Handler).UpdateRoutineSchedule, `{"enabled":false}`},
		{"sandbox test: create", nil, 0, (*Handler).TestSandbox, `{}`},
		{"sandbox test: start", nil, 1, (*Handler).TestSandbox, `{}`},
		{"sandbox test: mark", nil, 2, (*Handler).TestSandbox, `{}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, s, b := newStubHandler(t, newStubRunner())
			id := ""
			if tc.seed != nil {
				id = tc.seed(t, s)
			}
			b.failSavesAfter(tc.saves)
			fn := func(w http.ResponseWriter, r *http.Request) { tc.fn(h, w, r) }
			wantReply(t, serve(fn, http.MethodPost, "/", tc.body, id), http.StatusInternalServerError, "disk full")
		})
	}
}

// Files of a task that exist but cannot be read are an error, unlike files that
// were never written.
func TestStoreFailure_UnreadableTaskFiles(t *testing.T) {
	h, s, b := newStubHandler(t, newStubRunner())
	id := seedTaskIn(t, s, store.TaskStatusDone, "")
	b.failBlobReads()
	call := func(fn func(http.ResponseWriter, *http.Request, uuid.UUID), target string) *httptest.ResponseRecorder {
		return serve(idCall(fn, id), http.MethodGet, target, "", "")
	}
	wantReply(t, call(h.GetOversight, "/"), http.StatusInternalServerError, "failed to read oversight")
	wantReply(t, call(h.GetOversight, "/?phase=test"), http.StatusInternalServerError, "failed to read test oversight")
	wantReply(t, call(h.TaskCommits, "/"), http.StatusInternalServerError, "could not read task commit history")

	wantReply(t, serve(h.ListSummaries, http.MethodGet, "/", "", ""), http.StatusInternalServerError, "list summary owners")

	// A task whose oversight cannot be read is left out of the batch rather
	// than being generated over the unreadable file.
	if err := s.UpdateTaskTurns(t.Context(), id, 2); err != nil {
		t.Fatal(err)
	}
	rec := serve(h.GenerateMissingOversight, http.MethodPost, "/", "", "")
	wantReply(t, rec, http.StatusOK, `"queued":0`)
}

func TestStoreFailure_UnreadableTurnUsage(t *testing.T) {
	h := newTestHandler(t)
	id := seedTaskIn(t, h.store, store.TaskStatusDone, "")
	// A directory in place of the log makes it unreadable on every system.
	if err := os.MkdirAll(filepath.Join(h.store.DataDir(), id.String(), "turn-usage.jsonl"), 0o750); err != nil {
		t.Fatal(err)
	}
	rec := serve(idCall(h.GetTurnUsage, id), http.MethodGet, "/", "", "")
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500 (body %s)", rec.Code, rec.Body)
	}
}

// The index is rebuilt task by task, so a request the client gave up on stops
// it and is reported.
func TestStoreFailure_RebuildIndexStopsWithTheRequest(t *testing.T) {
	h, s, _ := newStubHandler(t, newStubRunner())
	seedTaskIn(t, s, store.TaskStatusBacklog, "")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	rec := httptest.NewRecorder()
	h.RebuildIndex(rec, httptest.NewRequest(http.MethodPost, "/", nil).WithContext(ctx))
	wantReply(t, rec, http.StatusInternalServerError, "rebuild failed: context canceled")
}

// Event writes are best effort: the change itself succeeds.
func TestStoreFailure_EventsAreBestEffort(t *testing.T) {
	h, s, b := newStubHandler(t, newStubRunner())
	id := seedTaskIn(t, s, store.TaskStatusDone, "")
	b.failEvents()
	wantReply(t, serve(idCall(h.UpdateTask, id), http.MethodPatch, "/", `{"archived":true}`, ""), http.StatusOK, `"archived":true`)
	if hasEventText(t, s, id, store.EventTypeStateChange, "archived") {
		t.Error("an event is listed although it was not written")
	}
}
