// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/store"
)

func TestTaskRequest_BatchRefusals(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	many := `{"tasks":[` + strings.TrimSuffix(strings.Repeat(`{"prompt":"x"},`, 51), ",") + `]}`
	cases := []struct {
		name, body string
		code       int
		text       string
	}{
		{"malformed", `{`, http.StatusBadRequest, `"invalid_body"`},
		{"too many", many, http.StatusBadRequest, `"task_batch_size"`},
		{"blank prompt with ref", `{"tasks":[{"ref":"a","prompt":" "}]}`, http.StatusBadRequest, `"task_prompt_missing"`},
		{"blank prompt without ref", `{"tasks":[{"prompt":""}]}`, http.StatusBadRequest, `"task_prompt_missing"`},
		{
			"harness by activity", `{"tasks":[{"prompt":"x"},{"ref":"y","prompt":"y","sandbox_by_activity":{"title":"none"}}]}`,
			http.StatusUnprocessableEntity, `"task_harness_unknown"`,
		},
		{
			"cycle names only its members",
			`{"tasks":[{"ref":"free","prompt":"x"},{"ref":"a","prompt":"x","depends_on_refs":["b"]},{"ref":"b","prompt":"x","depends_on_refs":["a"]}]}`,
			http.StatusUnprocessableEntity, `"cycle":["a","b"]`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wantReply(t, a.do(http.MethodPost, "/tasks/batch", tc.body), tc.code, tc.text)
		})
	}
	if tasks := a.s.ListTasks(t.Context(), true); len(tasks) != 0 {
		t.Errorf("refused batches left %d tasks behind", len(tasks))
	}
}

// Tasks of a batch belong to the signed-in caller, and may depend on tasks that
// have dependencies of their own.
func TestTaskRequest_BatchRecordsOwnerAndOuterDependencies(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	first := a.seed(t, store.TaskStatusBacklog, "")
	second, err := a.s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{
		Prompt: "after first", DependsOn: []string{first.String()}, OrgID: "org-1",
	})
	must(t, err)
	body := `{"tasks":[{"prompt":"last","depends_on_refs":["` + second.ID.String() + `"]}]}`
	a.signIn(t, "user-1", "org-1")
	rec := a.do(http.MethodPost, "/tasks/batch", body)
	wantReply(t, rec, http.StatusCreated, "")
	got := decode[struct {
		Tasks []store.Task `json:"tasks"`
	}](t, rec).Tasks
	if len(got) != 1 || got[0].CreatedBy != "user-1" || got[0].OrgID != "org-1" {
		t.Fatalf("created = %+v, want one task of user-1 in org-1", got)
	}
	if !slices.Equal(got[0].DependsOn, []string{second.ID.String()}) {
		t.Errorf("depends on %v, want %s", got[0].DependsOn, second.ID)
	}
}

func TestTaskRequest_InvalidFieldsAreRefused(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusBacklog, "")
	wantReply(t, a.do(http.MethodPost, "/tasks", `{"prompt":"x","custom_pass_patterns":["("]}`),
		http.StatusBadRequest, `"task_pattern_invalid"`)
	wantReply(t, a.patch(id, `{"scheduled_at":"tomorrow"}`),
		http.StatusBadRequest, "task_schedule_invalid")
	wantReply(t, a.do(http.MethodDelete, taskPath(id), `{"reason":`),
		http.StatusBadRequest, "invalid_body")
	if got := a.task(t, id); got.ScheduledAt != nil {
		t.Errorf("scheduled_at = %v, want none", got.ScheduledAt)
	}
}

// Fields that are not part of a change keep their value.
func TestTaskRequest_PartialEditKeepsTheRest(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusBacklog, "")
	patch := func(body string) *store.Task {
		t.Helper()
		wantReply(t, a.patch(id, body), http.StatusOK, id.String())
		return a.task(t, id)
	}
	patch(`{"custom_pass_patterns":["ok$"]}`)
	got := patch(`{"custom_fail_patterns":["bad$"]}`)
	if !slices.Equal(got.CustomPassPatterns, []string{"ok$"}) || !slices.Equal(got.CustomFailPatterns, []string{"bad$"}) {
		t.Errorf("patterns = %v and %v, want ok$ and bad$", got.CustomPassPatterns, got.CustomFailPatterns)
	}
	got = patch(`{"sandbox_by_activity":{"title":"claude"}}`)
	if got.SandboxByActivity[store.SandboxActivityTitle] != harness.Claude {
		t.Errorf("sandbox by activity = %v, want claude for title", got.SandboxByActivity)
	}
	if got.Prompt != "add a parser" {
		t.Errorf("prompt = %q, want it unchanged", got.Prompt)
	}
}

// Starting a task again continues its session unless a fresh start was asked
// for, and a fresh start removes the old worktrees.
func TestTaskRequest_RetryAndStart(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, retry string
		session     string
		cleanups    int
	}{
		{"resume", `{"status":"backlog"}`, "sess-1", 0},
		{"fresh start", `{"status":"backlog","fresh_start":true}`, "", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newAPI(t)
			id := a.seed(t, store.TaskStatusFailed, "sess-1")
			must(t, a.s.UpdateTaskWorktrees(t.Context(), id, map[string]string{"/repo": "/wt"}, "task/x"))
			wantReply(t, a.patch(id, tc.retry), http.StatusOK, `"status":"backlog"`)
			if n := len(a.r.CleanupWorktreesCalls); n != tc.cleanups {
				t.Errorf("worktree cleanups = %d, want %d", n, tc.cleanups)
			}
			wantReply(t, a.patch(id, `{"status":"in_progress"}`), http.StatusOK, `"status":"in_progress"`)
			if run, _ := a.r.run(id); run.session != tc.session {
				t.Errorf("started with session %q, want %q", run.session, tc.session)
			}
		})
	}
}

// What a task put out before it began again would stand among the output of the next run, whose
// turns have the same numbers.
func TestTaskRequest_RetryLeavesNoEarlierOutput(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusFailed, "sess-1")
	for turn := 1; turn <= 2; turn++ {
		must(t, a.s.SaveTurnOutput(t.Context(), id, turn, store.TurnOutput{Stdout: fmt.Appendf(nil, "earlier %d", turn), Stderr: []byte("warning")}))
	}
	wantReply(t, a.patch(id, `{"status":"backlog"}`), http.StatusOK, `"turns":0`)
	must(t, a.s.SaveTurnOutput(t.Context(), id, 1, store.TurnOutput{Stdout: []byte("now")}))
	if got := a.get(id, "/logs").Body.String(); got != "now\n" {
		t.Errorf("output = %q, want only that of the new run", got)
	}
}

// The timeline names the person as the one who started or retried a task.
func TestTaskRequest_StatusChangeIsRecorded(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	for from, to := range map[store.TaskStatus]string{store.TaskStatusBacklog: "in_progress", store.TaskStatusFailed: "backlog"} {
		id := a.seed(t, from, "")
		wantReply(t, a.patch(id, `{"status":"`+to+`"}`), http.StatusOK, `"status":"`+to+`"`)
		if !a.hasEvent(t, id, store.EventTypeStateChange, `"to":"`+to+`","trigger":"user"`) {
			t.Errorf("the move of a person from %s to %s is not on the timeline", from, to)
		}
	}
}

// A test run does not count against the limit for ordinary tasks, so it starts
// even when no slot is free.
func TestTaskRequest_TestRunStartsWithoutAFreeSlot(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.seed(t, store.TaskStatusInProgress, "")
	id := a.seed(t, store.TaskStatusBacklog, "sess-1")

	start := func() *httptest.ResponseRecorder {
		return a.patch(id, `{"status":"in_progress"}`)
	}
	wantReply(t, start(), http.StatusConflict, `"code":"parallel_limit"`)
	wantReply(t, start(), http.StatusConflict, `"details":{"limit":1}`)
	must(t, a.s.UpdateTaskTestRun(t.Context(), id, true, ""))
	wantReply(t, start(), http.StatusOK, `"status":"in_progress"`)
	if run, _ := a.r.run(id); run.session != "sess-1" {
		t.Errorf("started with session %q, want sess-1", run.session)
	}
}

// Deleting or cancelling a task removes its worktrees.
func TestTaskRequest_RemovalCleansWorktrees(t *testing.T) {
	t.Parallel()
	for name, remove := range map[string]func(*api, uuid.UUID) *httptest.ResponseRecorder{
		"delete": func(a *api, id uuid.UUID) *httptest.ResponseRecorder {
			return a.do(http.MethodDelete, taskPath(id), "")
		},
		"cancel": func(a *api, id uuid.UUID) *httptest.ResponseRecorder {
			return a.patch(id, `{"status":"cancelled"}`)
		},
	} {
		t.Run(name, func(t *testing.T) {
			a := newAPI(t)
			id := a.seed(t, store.TaskStatusWaiting, "")
			must(t, a.s.UpdateTaskWorktrees(t.Context(), id, map[string]string{"/repo": "/wt"}, "task/x"))
			if rec := remove(a, id); rec.Code/100 != 2 {
				t.Fatalf("status = %d (body %s)", rec.Code, rec.Body)
			}
			if !slices.Equal(a.r.CleanupWorktreesCalls, []uuid.UUID{id}) {
				t.Errorf("cleaned worktrees of %v, want %s", a.r.CleanupWorktreesCalls, id)
			}
		})
	}
}

// The store says that a running task is over before its agent is stopped, so that
// a run which is between two turns sees it. The working copy goes last. One that
// was deleted comes back from the trash as cancelled, since nothing works on it.
func TestTaskRequest_RemovalStopsTheAgentInOrder(t *testing.T) {
	t.Parallel()
	for stored, remove := range map[string]func(*api, uuid.UUID) *httptest.ResponseRecorder{
		"deleted": func(a *api, id uuid.UUID) *httptest.ResponseRecorder {
			return a.do(http.MethodDelete, taskPath(id), "")
		},
		"cancelled": func(a *api, id uuid.UUID) *httptest.ResponseRecorder {
			return a.patch(id, `{"status":"cancelled"}`)
		},
	} {
		t.Run(stored, func(t *testing.T) {
			a := newAPI(t)
			id := a.seed(t, store.TaskStatusInProgress, "")
			must(t, a.s.UpdateTaskWorktrees(t.Context(), id, map[string]string{"/repo": "/wt"}, "task/x"))
			var steps []string
			a.r.onStop = func(id uuid.UUID) {
				status := "deleted"
				if task, err := a.s.GetTask(t.Context(), id); err == nil {
					status = string(task.Status)
				}
				steps = append(steps, "stopped when "+status)
			}
			a.r.onCleanup = func(uuid.UUID) { steps = append(steps, "cleaned up") }
			if rec := remove(a, id); rec.Code/100 != 2 {
				t.Fatalf("status = %d (body %s)", rec.Code, rec.Body)
			}
			if want := []string{"stopped when " + stored, "cleaned up"}; !slices.Equal(steps, want) {
				t.Errorf("steps = %q, want %q", steps, want)
			}
			if stored == "deleted" {
				wantReply(t, a.patch(id, `{"deleted":false}`), http.StatusOK, `"status":"cancelled"`)
			}
		})
	}
}

// While the work of a task is being committed, its working copy is in use.
func TestTaskRequest_DeleteWaitsForTheCommit(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusCommitting, "sess-1")
	must(t, a.s.UpdateTaskWorktrees(t.Context(), id, map[string]string{"/repo": "/wt"}, "task/x"))
	wantReply(t, a.do(http.MethodDelete, taskPath(id), ""), http.StatusConflict, "task_committing")
	if len(a.r.CleanupWorktreesCalls) != 0 || a.status(t, id) != store.TaskStatusCommitting {
		t.Error("the task was changed although it is being committed")
	}
}

// A task that cannot be put in the trash keeps its work.
func TestTaskRequest_FailedDeleteKeepsTheWork(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusWaiting, "")
	must(t, a.s.UpdateTaskWorktrees(t.Context(), id, map[string]string{"/repo": "/wt"}, "task/x"))
	a.b.failBlobWrites()
	wantReply(t, a.do(http.MethodDelete, taskPath(id), ""), http.StatusInternalServerError, "task_not_saved")
	if len(a.r.CleanupWorktreesCalls) != 0 {
		t.Error("the worktrees are gone although the task is still there")
	}
}

func TestTaskRequest_EventFilters(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusBacklog, "")
	for _, typ := range []store.EventType{store.EventTypeSystem, store.EventTypeError} {
		must(t, a.s.InsertEvent(t.Context(), id, typ, map[string]string{"x": "y"}))
	}
	// Empty entries in the filter are ignored; a filter of only empty entries
	// is no filter.
	for query, want := range map[string]int{"types=,system,": 1, "types=system,error": 2, "types=,": 2, "types=output": 0} {
		rec := a.get(id, "/events?"+query)
		wantReply(t, rec, http.StatusOK, `"events":[`)
		if got := decode[store.EventsPage](t, rec); len(got.Events) != want {
			t.Errorf("%s: %d events, want %d", query, len(got.Events), want)
		}
	}
}
