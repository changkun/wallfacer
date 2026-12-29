// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
)

func TestTaskSizes(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	type size struct{ Files, Added, Removed int }
	sizes := func() map[uuid.UUID]size {
		t.Helper()
		rec := a.do(http.MethodGet, "/tasks/sizes", "")
		wantReply(t, rec, http.StatusOK, "")
		return decode[struct {
			Sizes map[uuid.UUID]size `json:"sizes"`
		}](t, rec).Sizes
	}
	repo := newRepo(t)
	commitFile(t, repo, "list.txt", "one\ntwo\nthree\n")
	add := func(status store.TaskStatus, files map[string]string) (uuid.UUID, string) {
		t.Helper()
		tree := filepath.Join(t.TempDir(), "tree")
		git(t, repo, "worktree", "add", "-q", "--detach", tree)
		for name, text := range files {
			must(t, os.WriteFile(filepath.Join(tree, name), []byte(text), 0o600))
		}
		id := a.seed(t, status, "")
		must(t, a.s.UpdateTaskWorktrees(t.Context(), id, map[string]string{repo: tree}, "task/x"))
		return id, tree
	}
	// Lines that look like the head of a patch are lines like any other.
	waiting, tree := add(store.TaskStatusWaiting, map[string]string{"list.txt": "one\n++ two\nthree\nfour\n", "new.txt": "-- a\n+++ b\n"})
	works, _ := add(store.TaskStatusInProgress, map[string]string{"list.txt": "one\n"})
	add(store.TaskStatusWaiting, nil) // has changed nothing
	a.seed(t, store.TaskStatusBacklog, "")
	archived, _ := add(store.TaskStatusFailed, map[string]string{"new.txt": "1\n"})
	must(t, a.s.SetTaskArchived(t.Context(), archived, true))

	if got, want := sizes(), (map[uuid.UUID]size{waiting: {2, 4, 1}, works: {1, 0, 2}}); !maps.Equal(got, want) {
		t.Errorf("sizes = %v, want %v", got, want)
	}
	must(t, os.WriteFile(filepath.Join(tree, "new.txt"), []byte("1\n"), 0o600))
	if got := sizes()[waiting]; got != (size{2, 3, 1}) {
		t.Errorf("after another change the size is %v", got)
	}

	a.signIn(t, "bob", "globex")
	wantReply(t, a.do(http.MethodGet, "/tasks/sizes", ""), http.StatusOK, `{"sizes":{}}`)
}
