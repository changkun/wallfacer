// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"os"

	"latere.ai/x/pkg/gitutil"
	"latere.ai/x/pkg/watcher"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// StartWaitingSyncWatcher starts a background goroutine that periodically
// checks all waiting tasks and automatically syncs any whose worktrees have
// fallen behind the default branch.
func (h *Handler) StartWaitingSyncWatcher(ctx context.Context) {
	h.startWatcher(ctx, "waiting-sync", watcher.Config{
		Interval: constants.WaitingSyncInterval,
		Action:   h.checkAndSyncWaitingTasks,
	})
}

// checkAndSyncWaitingTasks inspects every waiting task that has worktrees. If
// any worktree is behind the default branch it automatically transitions the
// task to in_progress and triggers SyncWorktrees, exactly as if the user had
// clicked the "Sync" button.
//
// Sync operations are lightweight git rebases — they start no agent
// and therefore bypass the regular task capacity check. This ensures
// waiting tasks stay up to date even when the board is running at full capacity.
//
// Shared cache design: this watcher, tryAutoTest, and tryAutoSubmit all call
// CommitsBehind for every waiting task on 30-second tickers. h.commitsBehindCache
// deduplicates those calls (TTL=20s) so all three watchers share a single
// post-fetch result per (repoPath, worktreePath) within each polling window.
// checkAndSyncWaitingTasks always invalidates the cache entry before calling
// CommitsBehind so the result reflects the just-fetched remote refs.
func (h *Handler) checkAndSyncWaitingTasks(ctx context.Context) {
	if !h.AutosyncEnabled() {
		return
	}
	if h.breakers["auto-sync"].isOpen() {
		return
	}

	type syncCandidate struct {
		task  store.Task
		store *store.Store
	}
	var syncCandidates []syncCandidate

	h.forCurrentStore(func(s *store.Store, _ []string) {
		tasks, err := s.ListTasksByStatus(ctx, store.TaskStatusWaiting)
		if err != nil {
			return
		}
		for i := range tasks {
			t := &tasks[i]
			if len(t.WorktreePaths) == 0 {
				continue
			}

			behind := false
			fetchFailed := false
			for repoPath, worktreePath := range t.WorktreePaths {
				if !gitutil.IsGitRepo(repoPath) || !gitutil.HasOriginRemote(repoPath) {
					continue
				}
				if _, err := os.Stat(worktreePath); err != nil {
					continue
				}
				if !gitutil.IsGitRepo(worktreePath) {
					continue
				}
				if fetchErr := gitutil.FetchOrigin(repoPath); fetchErr != nil {
					logger.Handler.Warn("auto-sync: git fetch failed; skipping CommitsBehind for this task",
						"task", t.ID, "repo", repoPath, "error", fetchErr)
					if recErr := s.RecordFetchFailure(ctx, t.ID, fetchErr.Error()); recErr != nil {
						logger.Handler.Warn("auto-sync: record fetch failure",
							"task", t.ID, "error", recErr)
					}
					fetchFailed = true
					break
				}
				h.commitsBehindCache.invalidate(repoPath, worktreePath)
				n, err := h.commitsBehindCache.cachedCommitsBehind(repoPath, worktreePath)
				if err != nil {
					logger.Handler.Warn("auto-sync: check commits behind",
						"task", t.ID, "repo", repoPath, "error", err)
					continue
				}
				if n > 0 {
					behind = true
					break
				}
			}
			if fetchFailed {
				continue
			}
			if err := s.ClearFetchFailure(ctx, t.ID); err != nil {
				logger.Handler.Warn("auto-sync: clear fetch failure", "task", t.ID, "error", err)
			}
			if behind {
				unfinished, err := unfinishedInWorktrees(ctx, t)
				if err != nil {
					logger.Handler.Warn("auto-sync: check for an unfinished git operation", "task", t.ID, "error", err)
				}
				if err != nil || unfinished {
					continue
				}
				syncCandidates = append(syncCandidates, syncCandidate{task: *t, store: s})
			}
		}
	})

	for _, sc := range syncCandidates {
		t := &sc.task
		logger.Handler.Info("auto-sync: waiting task behind default branch, syncing",
			"task", t.ID)

		promoteMu.Lock()
		freshTask, freshErr := sc.store.GetTask(ctx, t.ID)
		if freshErr != nil || freshTask == nil || freshTask.Status != store.TaskStatusWaiting {
			promoteMu.Unlock()
			continue
		}
		if err := sc.store.UpdateTaskStatus(ctx, t.ID, store.TaskStatusInProgress); err != nil {
			promoteMu.Unlock()
			logger.Handler.Error("auto-sync: update task status", "task", t.ID, "error", err)
			h.breakers["auto-sync"].recordFailure(&t.ID, err.Error())
			continue
		}
		h.incAutoimplementAction("sync_watcher", "synced")
		h.insertEventOrLog(ctx, t.ID, store.EventTypeStateChange,
			store.NewStateChangeData(store.TaskStatusWaiting, store.TaskStatusInProgress, store.TriggerSync, nil))

		sessionID := ""
		if t.SessionID != nil {
			sessionID = *t.SessionID
		}
		h.diffCache.invalidate(t.ID)
		for repoPath, worktreePath := range t.WorktreePaths {
			h.commitsBehindCache.invalidate(repoPath, worktreePath)
		}
		taskID := t.ID
		worktreePaths := t.WorktreePaths
		promoteMu.Unlock()
		h.runner.SyncWorktreesBackground(taskID, sessionID, store.TaskStatusWaiting, func() {
			h.diffCache.invalidate(taskID)
			for repoPath, worktreePath := range worktreePaths {
				h.commitsBehindCache.invalidate(repoPath, worktreePath)
			}
		})
	}
	if !h.breakers["auto-sync"].isOpen() {
		h.breakers["auto-sync"].recordSuccess()
	}
}
