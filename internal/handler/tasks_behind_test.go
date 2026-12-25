// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"maps"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"latere.ai/x/pkg/authkit"

	"latere.ai/x/wallfacer/internal/store"
)

func TestTasksBehind(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	worktree := func(repo string) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), "tree")
		git(t, repo, "worktree", "add", "-q", "--detach", path)
		return path
	}
	repo, second, plain := newRepo(t), newRepo(t), t.TempDir()
	add := func(status store.TaskStatus, trees map[string]string) uuid.UUID {
		t.Helper()
		id := a.seed(t, status, "")
		must(t, a.s.UpdateTaskWorktrees(t.Context(), id, trees, "task/x"))
		return id
	}
	waiting := add(store.TaskStatusWaiting, map[string]string{repo: worktree(repo), second: worktree(second), plain: plain})
	failed := add(store.TaskStatusFailed, map[string]string{repo: worktree(repo)})
	add(store.TaskStatusInProgress, map[string]string{repo: worktree(repo)})
	add(store.TaskStatusFailed, map[string]string{repo: filepath.Join(t.TempDir(), "gone")})
	archived := add(store.TaskStatusFailed, map[string]string{repo: worktree(repo)})
	must(t, a.s.SetTaskArchived(t.Context(), archived, true))
	commitFile(t, repo, "one.txt", "1\n")
	commitFile(t, repo, "two.txt", "2\n")
	commitFile(t, second, "three.txt", "3\n")
	add(store.TaskStatusWaiting, map[string]string{repo: worktree(repo)}) // up to date

	type reply struct {
		Behind map[uuid.UUID]int `json:"behind"`
	}
	rec := a.do(http.MethodGet, "/api/tasks/behind", "")
	wantReply(t, rec, http.StatusOK, "")
	if got, want := decode[reply](t, rec).Behind, (map[uuid.UUID]int{waiting: 3, failed: 2}); !maps.Equal(got, want) {
		t.Errorf("behind = %v, want %v", got, want)
	}

	a.user = &authkit.Identity{Sub: "bob", OrgID: "globex"}
	wantReply(t, a.do(http.MethodGet, "/api/tasks/behind", ""), http.StatusOK, `{"behind":{}}`)
}
