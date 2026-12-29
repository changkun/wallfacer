// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// Many decide about the same work at the same moment. One of them gets what they want, so the
// work is not landed twice, nor tested while it lands.
func TestTaskRequests_AtOnceDecideOnce(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	for range 30 {
		id := a.seed(t, store.TaskStatusWaiting, "sess-1")
		var (
			granted atomic.Int32
			all     sync.WaitGroup
			begin   = make(chan struct{})
			before  = a.r.started()
		)
		for i := range 16 {
			want := []string{"/done", "/test"}[i%2]
			all.Go(func() {
				<-begin
				switch rec := a.post(id, want, "{}"); rec.Code {
				case http.StatusOK:
					granted.Add(1)
				case http.StatusConflict:
				default:
					t.Errorf("%s answers %d: %s", want, rec.Code, rec.Body)
				}
			})
		}
		close(begin)
		all.Wait()
		if n := a.r.started() - before; n != 1 || granted.Load() != 1 {
			t.Fatalf("%d requests were granted, and %d tests or landings have begun", granted.Load(), n)
		}
		if task := a.task(t, id); task.IsTestRun != (task.Status == store.TaskStatusInProgress) {
			t.Fatalf("the task is %s, and tested: %t", task.Status, task.IsTestRun)
		}
	}
}

// Automation has found the tasks to start before it starts the first. What counts for the
// next one is how it is when its turn comes.
func TestAutomation_StartsATaskAsItIsByThen(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		change func(*api, uuid.UUID) error
		starts bool
	}{
		"the prompt was edited": {func(a *api, id uuid.UUID) error {
			return a.s.EditTask(t.Context(), id, store.TaskEdit{Prompt: new("as edited")})
		}, true},
		"the task was cancelled": {func(a *api, id uuid.UUID) error {
			return a.s.CancelTask(t.Context(), id)
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newAPI(t)
			wantReply(t, a.do(http.MethodPut, "/api/env", `{"max_parallel_tasks":2}`), http.StatusNoContent, "")
			next := a.seed(t, store.TaskStatusBacklog, "")
			first := a.seed(t, store.TaskStatusBacklog, "") // a new task is above the others
			a.r.onRun = func(id uuid.UUID) {
				if id == first {
					must(t, tc.change(a, next))
				}
			}
			a.switchOn(t, "autoimplement")
			if _, started := a.r.run(first); !started {
				t.Fatal("the first task has not started")
			}
			run, started := a.r.run(next)
			if started != tc.starts || started && run.prompt != "as edited" {
				t.Errorf("the next task has started: %t, with %q", started, run.prompt)
			}
			if why, paused := a.pausedFor(t, "auto-promote"); paused {
				t.Errorf("what a person does counts as a failure of the automation: %s", why)
			}
		})
	}
}

// A new task that a person starts stands in the backlog, where the automation looks for tasks.
// It is started once, for the person.
func TestDispatch_StartsATaskThatAutomationWouldStartToo(t *testing.T) {
	t.Parallel()
	folder := testrepo.New(t, "file.txt", "x\n")
	spectest.WriteSpec(t, folder, "export.md", "validated", "Export the week.", nil, nil)
	a := newAPI(t, folder)
	a.switchOn(t, "autoimplement")
	a.automate(t)
	a.r.onTitle = func(id uuid.UUID) {
		waittest.For(t, waitLimit, func() bool { return a.status(t, id) == store.TaskStatusInProgress })
	}
	rec := a.do(http.MethodPost, "/specs/transition", `{"action":"dispatch","run":true,"paths":["specs/export.md"]}`)
	wantReply(t, rec, http.StatusCreated, `"errors":[]`)
	id := a.s.ListTasks(t.Context(), false)[0].ID
	a.stop()
	a.settle(t)
	if a.r.started() != 1 || a.hasEvent(t, id, store.EventTypeStateChange, string(store.TriggerAutoPromote)) {
		t.Errorf("%d agents work on the task, or not for the person", a.r.started())
	}
}

// A task that begins afresh loses its working copies, which can take a while. Its agent does not
// go on in them because of a message that comes meanwhile.
func TestRetry_AfreshIsNotDisturbed(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seedWith(t, store.TaskStatusWaiting, "sess-1", "/repo", "/copy")
	a.r.onCleanup = func(uuid.UUID) {
		wantReply(t, a.post(id, "/feedback", `{"message":"Use a map."}`), http.StatusConflict, "task_changed")
	}
	wantReply(t, a.patch(id, `{"status":"backlog","fresh_start":true}`), http.StatusOK, `"status":"backlog"`)
	if _, works := a.r.run(id); works {
		t.Error("an agent works on a task of the backlog")
	}
}

// A task that was cancelled can begin again, but not in the working copy that is removed.
func TestRetry_WaitsUntilACancelledTaskHasLeft(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seedWith(t, store.TaskStatusInProgress, "sess-1", "/repo", "/copy")
	again := func(status int, want string) { wantReply(t, a.patch(id, `{"status":"backlog"}`), status, want) }
	a.r.onCleanup = func(uuid.UUID) { again(http.StatusConflict, "task_changed") }
	wantReply(t, a.patch(id, `{"status":"cancelled"}`), http.StatusOK, `"status":"cancelled"`)
	again(http.StatusOK, `"status":"backlog"`)
}
