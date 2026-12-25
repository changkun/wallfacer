// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"os"
	"sync"

	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"
	"latere.ai/x/pkg/gitutil"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// tasksBehind holds the tasks whose base branches have moved on.
//
//ts:export TasksBehind
type tasksBehind struct {
	// Behind is, by task id, how many commits the base branches have that the
	// task has not, over all its repositories. Tasks that are up to date are
	// left out.
	Behind map[uuid.UUID]int `json:"behind"`
}

// ListTasksBehind answers GET /api/tasks/behind for the live tasks that wait or
// have failed and still have a worktree.
func (h *Handler) ListTasksBehind(w http.ResponseWriter, r *http.Request) {
	s, ok := h.requireStore(w, r)
	if !ok {
		return
	}
	var mu sync.Mutex
	behind := map[uuid.UUID]int{}
	var checks errgroup.Group
	checks.SetLimit(8) // each runs git
	for _, task := range s.TasksForPrincipal(r.Context(), principalFromRequest(r), false) {
		if task.Status != store.TaskStatusWaiting && task.Status != store.TaskStatusFailed {
			continue
		}
		for repo, worktree := range task.WorktreePaths {
			checks.Go(func() error {
				if _, err := os.Stat(worktree); err != nil || !gitutil.IsGitRepo(repo) {
					return nil
				}
				n, err := h.commitsBehindCache.cachedCommitsBehind(repo, worktree)
				if err != nil {
					logger.Handler.Warn("count the commits a task is behind", "task", task.ID, "repo", repo, "error", err)
					return nil
				}
				if n > 0 {
					mu.Lock()
					behind[task.ID] += n
					mu.Unlock()
				}
				return nil
			})
		}
	}
	_ = checks.Wait() // none returns an error
	httpjson.Write(w, http.StatusOK, tasksBehind{behind})
}
