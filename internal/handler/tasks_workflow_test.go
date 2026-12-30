// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
	"latere.ai/x/wallfacer/internal/workspace"
)

// mine is an agent that the person has made, which a task can run alone.
func (a *api) mine(t *testing.T) {
	t.Helper()
	a.r.definitions = t.TempDir()
	wantReply(t, a.do(http.MethodPost, "/api/agents", `{"slug":"mine","title":"Mine","prompt_tmpl":"Do it."}`), http.StatusCreated, "")
}

// A task that names no workflow gets that of the workspace, whoever makes it, and keeps it when
// the workspace gets another one.
func TestWorkflowOfAWorkspace(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	own := "/api/workspaces/" + a.ws
	a.mine(t)
	wantReply(t, a.do(http.MethodPut, own, `{"workflow":"nobody-made-it"}`), http.StatusUnprocessableEntity, "task_flow_unknown")
	wantReply(t, a.do(http.MethodPut, own, `{"workflow":"agent/mine"}`), http.StatusOK, `"workflow":"agent/mine"`)

	wantReply(t, a.do(http.MethodPost, "/tasks", `{"prompt":"by a person"}`), http.StatusCreated, "")
	wantReply(t, a.do(http.MethodPost, "/tasks", `{"prompt":"with one agent","flow":"agent/impl"}`), http.StatusCreated, "")
	wantReply(t, a.do(http.MethodPost, "/tasks/batch", `{"tasks":[{"prompt":"one of a batch"}]}`), http.StatusCreated, "")
	a.happens(t, calendar.Step{Action: calendar.StartTask, Event: calendar.Event{ID: "e", Title: "Lunch", Start: time.Now()}, Plan: calendar.Plan{Task: "by the schedule"}})
	made := a.do(http.MethodPost, "/routines", `{"prompt":"by a routine","interval_minutes":60}`)
	wantReply(t, made, http.StatusCreated, "")
	routine := decode[store.Task](t, made).ID.String()
	wantReply(t, a.do(http.MethodPost, "/routines/"+routine+"/trigger", ""), http.StatusAccepted, "")
	a.settle(t)

	wantReply(t, a.do(http.MethodPut, own, `{"workflow":""}`), http.StatusOK, `"workflow":"implement"`)
	wantReply(t, a.do(http.MethodPost, "/tasks", `{"prompt":"later"}`), http.StatusCreated, "")

	want := map[string]string{
		"by a person": "agent/mine", "with one agent": "agent/impl", "one of a batch": "agent/mine",
		"by the schedule": "agent/mine", "by a routine": "agent/mine", "later": "",
	}
	testwait.For(t, func() bool { return len(a.s.ListTasks(t.Context(), true)) == len(want)+1 })
	for _, task := range a.s.ListTasks(t.Context(), true) {
		if task.IsRoutine() {
			if task.FlowID != "" {
				t.Errorf("the routine itself runs %q", task.FlowID)
			}
			continue
		}
		if flow, known := want[task.Prompt]; !known || task.FlowID != flow {
			t.Errorf("%q runs %q, want %q", task.Prompt, task.FlowID, flow)
		}
		delete(want, task.Prompt)
	}
	if len(want) > 0 {
		t.Errorf("no tasks for %v", want)
	}
}

// A workflow is a file, which can be gone when a task is made.
func TestWorkflowOfAWorkspace_Gone(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	_, err := a.m.Update(a.ws, func(ws *workspace.Workspace) error { ws.Workflow = "gone"; return nil })
	must(t, err)
	wantReply(t, a.do(http.MethodGet, "/api/workspaces", ""), http.StatusOK, `"workflow":"implement"`)
	made := a.do(http.MethodPost, "/tasks", `{"prompt":"a"}`)
	wantReply(t, made, http.StatusCreated, "")
	if task := decode[store.Task](t, made); task.FlowID != "" {
		t.Errorf("the task runs %q", task.FlowID)
	}
}

// The workflow of a task can be chosen until it begins.
func TestTaskEdit_Workflow(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.mine(t)
	planned := a.seed(t, store.TaskStatusBacklog, "")
	wantReply(t, a.patch(planned, `{"flow":"agent/title"}`), http.StatusUnprocessableEntity, "task_flow_unknown")
	wantReply(t, a.patch(planned, `{"flow":"agent/mine"}`), http.StatusOK, `"flow_id":"agent/mine"`)
	wantReply(t, a.patch(planned, `{"flow":""}`), http.StatusOK, "")
	if task := a.task(t, planned); task.FlowID != "" {
		t.Errorf("the task runs %q", task.FlowID)
	}
	wantReply(t, a.patch(a.seed(t, store.TaskStatusWaiting, "s"), `{"flow":"agent/mine"}`), http.StatusConflict, "task_not_in_backlog")
}
