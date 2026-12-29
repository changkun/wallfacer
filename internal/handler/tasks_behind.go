// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"
	"os"
	"sync"

	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"
	"latere.ai/x/pkg/gitutil"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gitorigin"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workcopy"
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

// ListTasksBehind answers GET …/tasks/behind for the live tasks that wait or
// have failed and still have a worktree.
func (b *Board) ListTasksBehind(w http.ResponseWriter, r *http.Request) {
	ctx, s := r.Context(), b.store
	var mu sync.Mutex
	behind := map[uuid.UUID]int{}
	var checks errgroup.Group
	checks.SetLimit(8) // each runs git
	count := func(task *store.Task, repo, worktree string) {
		if _, err := os.Stat(workcopy.At(worktree)); err != nil || !gitutil.IsGitRepo(repo) {
			return
		}
		// The board asks right after a merge, which an earlier count misses.
		n, err := b.countBehind(ctx, task, repo)
		if err != nil {
			logger.Handler.Warn("count the commits a task is behind", "task", task.ID, "repo", repo, "error", err)
			return
		}
		if n > 0 {
			mu.Lock()
			behind[task.ID] += n
			mu.Unlock()
		}
	}
	for _, task := range s.TasksForPrincipal(ctx, principalFromRequest(r), false) {
		if task.Status != store.TaskStatusWaiting && task.Status != store.TaskStatusFailed {
			continue
		}
		for repo, worktree := range task.WorktreePaths {
			checks.Go(func() error {
				count(&task, repo, worktree)
				return nil
			})
		}
	}
	_ = checks.Wait() // no check returns an error
	reply.JSON(w, http.StatusOK, tasksBehind{behind})
}

// worktreesWithRemote returns the worktrees of a task, by repository, whose base
// branch can move on elsewhere. The others have nothing to fetch.
func worktreesWithRemote(ctx context.Context, t *store.Task) map[string]string {
	found := map[string]string{}
	for repo, worktree := range t.WorktreePaths {
		if gitorigin.IsSet(ctx, repo) && !worktreeMissing(worktree) {
			found[repo] = worktree
		}
	}
	return found
}

// countBehind counts the commits that the target of a task has in repo and its
// worktree has not, as of the last fetch.
func (b *Board) countBehind(ctx context.Context, t *store.Task, repo string) (int, error) {
	n, err := runner.Behind(ctx, t, repo, b.lands(ctx, t, repo))
	b.commitsBehindCache.set(repo, t.WorktreePaths[repo], n, err)
	return n, err
}

// commitsBehind adds up countBehind over the repositories of a task that have a
// remote. An earlier count will do. It counts what it can: with an error comes
// the number for the other repositories.
func (b *Board) commitsBehind(ctx context.Context, t *store.Task) (behind int, err error) {
	for repo, worktree := range worktreesWithRemote(ctx, t) {
		n, countErr := b.commitsBehindCache.cached(repo, worktree, func() (int, error) { return b.countBehind(ctx, t, repo) })
		if countErr != nil {
			err = errors.Join(err, countErr)
			continue
		}
		behind += n
	}
	return behind, err
}

// upToDate reports whether a task is known to have all that its targets have.
func (b *Board) upToDate(ctx context.Context, t *store.Task) bool {
	n, err := b.commitsBehind(ctx, t)
	if err != nil {
		logger.Handler.Warn("automation leaves a task alone, because its target cannot be compared", "task", t.ID, "error", err)
	}
	return err == nil && n == 0
}
