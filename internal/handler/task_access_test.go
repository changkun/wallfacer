// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/store"
)

// The task counts of the open workspaces, which the task stream sends, leave out
// the tasks of others.
func TestTaskCounts_CountWhatTheCallerSees(t *testing.T) {
	t.Parallel()
	h, _, _ := newTestHandlerWithRealWorkspaceManager(t)
	s := h.store
	task, err := s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "secret", CreatedBy: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ForceUpdateTaskStatus(t.Context(), task.ID, store.TaskStatusWaiting); err != nil {
		t.Fatal(err)
	}
	waiting := func(viewer *store.Principal) (n int) {
		for _, workspace := range h.taskCounts(t.Context(), viewer) {
			n += workspace.Waiting
		}
		return n
	}
	if a, b, nobody := waiting(&store.Principal{Sub: "alice"}), waiting(&store.Principal{Sub: "bob"}), waiting(nil); a != 1 || b != 0 || nobody != 1 {
		t.Errorf("the owner has %d waiting tasks, somebody else %d and nobody signed in %d; want 1, 0 and 1", a, b, nobody)
	}
}

// A task of somebody else keeps a folder's git state as it is, without its name.
func TestRefuseIfTasksDepend_TaskOfAnotherPerson(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	task, err := h.store.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "secret", CreatedBy: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	if err := h.store.UpdateTaskWorktrees(t.Context(), task.ID, map[string]string{"/repo": "/tree"}, "task/x"); err != nil {
		t.Fatal(err)
	}
	if err := h.store.ForceUpdateTaskStatus(t.Context(), task.ID, store.TaskStatusWaiting); err != nil {
		t.Fatal(err)
	}
	refuse := func(w http.ResponseWriter, r *http.Request) { h.refuseIfTasksDepend(w, r, "/repo") }
	if got := askAs("bob", refuse, http.MethodPost, "/api/git/checkout", "").Body.String(); !strings.Contains(got, `"git_tasks_depend"`) || !strings.Contains(got, `"blocking_tasks":[]`) {
		t.Errorf("somebody else is told %s", got)
	}
	if got := askAs("alice", refuse, http.MethodPost, "/api/git/checkout", "").Body.String(); !strings.Contains(got, task.ID.String()) {
		t.Errorf("the owner is told %s", got)
	}
}
