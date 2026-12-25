// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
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
	s := h.currentStore()
	var mu sync.Mutex
	behind := map[uuid.UUID]int{}
	var checks errgroup.Group
	checks.SetLimit(8) // each runs git
	count := func(task uuid.UUID, repo, worktree string) {
		if _, err := os.Stat(worktree); err != nil || !gitutil.IsGitRepo(repo) {
			return
		}
		// The board asks right after a merge, which an earlier count misses.
		n, err := h.commitsBehindCache.countCommitsBehind(repo, worktree)
		if err != nil {
			logger.Handler.Warn("count the commits a task is behind", "task", task, "repo", repo, "error", err)
			return
		}
		if n > 0 {
			mu.Lock()
			behind[task] += n
			mu.Unlock()
		}
	}
	for _, task := range s.TasksForPrincipal(r.Context(), principalFromRequest(r), false) {
		if task.Status != store.TaskStatusWaiting && task.Status != store.TaskStatusFailed {
			continue
		}
		for repo, worktree := range task.WorktreePaths {
			checks.Go(func() error {
				count(task.ID, repo, worktree)
				return nil
			})
		}
	}
	_ = checks.Wait() // no check returns an error
	httpjson.Write(w, http.StatusOK, tasksBehind{behind})
}

// worktreesWithRemote returns the worktrees of a task, by repository, whose base
// branch can move on elsewhere. The others have nothing to fetch.
func worktreesWithRemote(t *store.Task) map[string]string {
	found := map[string]string{}
	for repo, worktree := range t.WorktreePaths {
		if gitutil.HasOriginRemote(repo) && !worktreeMissing(worktree) {
			found[repo] = worktree
		}
	}
	return found
}

// commitsBehind counts the commits that the base branches of a task have and its
// worktrees have not, as of the last fetch. It counts what it can: with an error
// comes the number for the other repositories.
func (h *Handler) commitsBehind(t *store.Task) (behind int, err error) {
	for repo, worktree := range worktreesWithRemote(t) {
		n, countErr := h.commitsBehindCache.cachedCommitsBehind(repo, worktree)
		if countErr != nil {
			err = errors.Join(err, countErr)
			continue
		}
		behind += n
	}
	return behind, err
}

// upToDate reports whether a task is known to have all that its base branches
// have.
func (h *Handler) upToDate(t *store.Task) bool {
	n, err := h.commitsBehind(t)
	if err != nil {
		logger.Handler.Warn("automation leaves a task alone, because its base branch cannot be compared", "task", t.ID, "error", err)
	}
	return err == nil && n == 0
}
