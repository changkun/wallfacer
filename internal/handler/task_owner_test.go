// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"path/filepath"
	"testing"

	"latere.ai/x/pkg/authkit"

	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/store"
)

// What a member of an organization makes in another way than on the board is on
// their board all the same: a routine, the tasks it makes and the task of a spec.
func TestTaskOwner_RoutinesAndSpecs(t *testing.T) {
	t.Parallel()
	repo := spectest.Repo(t)
	spectest.WriteSpec(t, repo, "local/links.md", "validated", "Check the links.", nil, nil)
	a := newManagedAPI(t)
	a.user = &authkit.Identity{Sub: "user-1", OrgID: "org-1"}
	made := decode[struct {
		ID string `json:"id"`
	}](t, a.do(http.MethodPost, "/api/workspaces", `{"folders":["`+filepath.ToSlash(repo)+`"]}`))
	wantReply(t, a.do(http.MethodPost, "/api/workspaces/"+made.ID+"/activate", ""), http.StatusOK, "")

	routine := decode[struct {
		ID string `json:"id"`
	}](t, a.do(http.MethodPost, "/api/routines", `{"prompt":"look for broken links","interval_minutes":60}`))
	wantReply(t, a.do(http.MethodPost, "/api/routines/"+routine.ID+"/trigger", ""), http.StatusAccepted, "")
	a.settle(t)
	wantReply(t, a.do(http.MethodPost, "/api/specs/transition", `{"action":"dispatch","paths":["specs/local/links.md"]}`), http.StatusCreated, "")

	tasks := decode[[]store.Task](t, a.do(http.MethodGet, "/api/tasks", ""))
	if len(tasks) != 3 {
		t.Fatalf("the board has %d tasks, want the routine, its task and the task of the spec", len(tasks))
	}
	for _, task := range tasks {
		if task.CreatedBy != "user-1" || task.OrgID != "org-1" {
			t.Errorf("the task %q belongs to %q in %q", task.Prompt, task.CreatedBy, task.OrgID)
		}
	}
}
