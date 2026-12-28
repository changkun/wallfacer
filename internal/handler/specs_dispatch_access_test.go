// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// askAs calls a handler for a signed-in person.
func askAs(who string, fn http.HandlerFunc, method, target, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	w := httptest.NewRecorder()
	fn(w, r.WithContext(auth.WithIdentity(r.Context(), &auth.Identity{Sub: who})))
	return w
}

// A spec whose task belongs to somebody else is not taken off the board, and
// neither the spec nor the task changes.
func TestUndispatchSpecs_TaskOfAnotherPerson(t *testing.T) {
	t.Parallel()
	f := newDispatchFixture(t)
	if err := workspace.SaveGroups(f.h.configDir, []workspace.Workspace{{ID: workspacetest.ID, DataKey: workspacetest.DataKey, Folders: []string{f.ws}}}); err != nil {
		t.Fatal(err)
	}
	const path = "specs/local/a.md"
	task, err := f.store.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "secret", CreatedBy: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	writeTestSpec(t, f.ws, path, dispatchedAs(task.ID.String()))
	undispatch := func(who string) string {
		return askAs(who, f.h.SpecTransition, http.MethodPost, "/api/specs/transition", `{"action":"undispatch","paths":["`+path+`"]}`).Body.String()
	}
	linked := func() bool {
		s, err := spec.ParseFile(filepath.Join(f.ws, path))
		if err != nil {
			t.Fatal(err)
		}
		return s.DispatchedTaskID != nil
	}

	if got := undispatch("bob"); !strings.Contains(got, `"task_not_found"`) || strings.Contains(got, task.ID.String()) {
		t.Errorf("somebody else is told %s", got)
	}
	if now, err := f.store.GetTask(t.Context(), task.ID); err != nil || now.Status != store.TaskStatusBacklog || !linked() {
		t.Errorf("the task is %+v (%v), linked %v, want both unchanged", now, err, linked())
	}
	undispatch("alice")
	if now, err := f.store.GetTask(t.Context(), task.ID); err != nil || now.Status != store.TaskStatusCancelled || linked() {
		t.Errorf("the task of the owner is %+v (%v), linked %v, want it cancelled", now, err, linked())
	}
}
