// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"testing"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/store"
)

// TestSpecFolders_SamePathInTwoFolders works on a spec whose path the first
// folder of the workspace has too. The tree names the folder of each spec, a
// request that names it changes that spec only, and the finished task reaches
// the spec it was made from.
func TestSpecFolders_SamePathInTwoFolders(t *testing.T) {
	t.Parallel()
	const path = "specs/local/a.md"
	f := newDispatchFixture(t)
	second := t.TempDir()
	folders := []string{f.ws, second}
	f.h = newHandler(t, f.store, f.runner, t.TempDir(), folders, nil)
	for _, folder := range folders {
		writeTestSpec(t, folder, path, testSpecDrafted)
	}

	rec := callRoute(t, f.h.GetSpecTree, http.MethodGet, "/api/specs/tree", "")
	var named []string
	for _, n := range decodeResponse[struct {
		Nodes []struct {
			Workspace string `json:"workspace"`
		} `json:"nodes"`
	}](t, rec).Nodes {
		named = append(named, n.Workspace)
	}
	if len(named) != 2 || named[0] != f.ws || named[1] != second {
		t.Errorf("folders of the specs = %q, want %q", named, folders)
	}

	wantStatus := func(folder string, want spec.Status) {
		t.Helper()
		if got := readSpec(t, folder, path).Status; got != want {
			t.Errorf("status in %s = %q, want %q", folder, got, want)
		}
	}
	wantResponse(t, doSpecTransition(t, f.h, map[string]any{"action": "validate", "path": path, "workspace": second}), http.StatusOK, "")
	wantStatus(f.ws, spec.StatusDrafted)
	wantStatus(second, spec.StatusValidated)

	wantResponse(t, doSpecTransition(t, f.h, map[string]any{"action": "dispatch", "paths": []string{path}, "workspace": second}), http.StatusCreated, "")
	task := f.tasks(t)[0]
	if task.SpecSourcePath != path || task.SpecSourceFolder != second {
		t.Errorf("the task is from %q in %q, want %q in %q", task.SpecSourcePath, task.SpecSourceFolder, path, second)
	}
	core.SpecCompletionHook(func() []spec.Place { return spectest.In(folders...) }, nil)(task)
	wantStatus(f.ws, spec.StatusDrafted)
	wantStatus(second, spec.StatusComplete)

	wantResponse(t, doSpecTransition(t, f.h, map[string]any{"action": "validate", "path": path, "workspace": t.TempDir()}),
		http.StatusBadRequest, "folder_not_in_workspace")
}

// TestSpecFolders_UndispatchWaitsForTheCommit takes back a spec while the changes
// of its task are being committed. The spec keeps the task until that is over.
func TestSpecFolders_UndispatchWaitsForTheCommit(t *testing.T) {
	t.Parallel()
	const path = "specs/local/a.md"
	f := newDispatchFixture(t)
	writeTestSpec(t, f.ws, path, testSpecValidated)
	f.dispatch(t, true, path)
	task := f.tasks(t)[0]
	if err := f.h.Store.ForceUpdateTaskStatus(t.Context(), task.ID, store.TaskStatusCommitting); err != nil {
		t.Fatal(err)
	}
	wantResponse(t, f.post(t, "undispatch", false, path), http.StatusBadRequest, "spec_task_committing")
	if got := f.tasks(t)[0].Status; got != store.TaskStatusCommitting || readSpec(t, f.ws, path).DispatchedTaskID == nil {
		t.Errorf("the task is %s and the spec does not name it any more", got)
	}
}

// TestSpecFolders_UndispatchStopsTheAgent takes back a spec while an agent works
// on its task. The agent is stopped, not only the card.
func TestSpecFolders_UndispatchStopsTheAgent(t *testing.T) {
	t.Parallel()
	const path = "specs/local/a.md"
	f := newDispatchFixture(t)
	writeTestSpec(t, f.ws, path, testSpecValidated)
	f.dispatch(t, true, path)
	wantResponse(t, f.post(t, "undispatch", false, path), http.StatusOK, "")
	task := f.tasks(t)[0]
	if calls := f.runner.KillCalls(); len(calls) != 1 || calls[0] != task.ID || task.Status != store.TaskStatusCancelled {
		t.Errorf("stopped %v, task is %s; want the agent of %s stopped", calls, task.Status, task.ID)
	}
}
