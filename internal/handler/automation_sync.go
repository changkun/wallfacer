// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"

	"latere.ai/x/pkg/gitutil"
	"latere.ai/x/pkg/watcher"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// StartWaitingSyncWatcher looks at regular intervals for waiting tasks whose
// base branch moved on.
func (h *Handler) StartWaitingSyncWatcher(ctx context.Context) {
	h.startWatcher(ctx, "waiting-sync", watcher.Config{
		Interval: constants.WaitingSyncInterval,
		Action:   h.checkAndSyncWaitingTasks,
	})
}

// checkAndSyncWaitingTasks rebases the waiting tasks that are behind their base
// branch, as if a person had pressed "Sync". No agent runs for it, so it does
// not wait for room.
func (h *Handler) checkAndSyncWaitingTasks(ctx context.Context) {
	if !h.AutosyncEnabled() || h.breakers["auto-sync"].isOpen() {
		return
	}
	s := h.currentStore()
	var behind []store.Task
	for _, t := range s.ListTasksByStatus(ctx, store.TaskStatusWaiting) {
		if h.canSync(ctx, s, &t) {
			behind = append(behind, t)
		}
	}
	for i := range behind {
		h.syncWaitingTask(ctx, s, &behind[i])
	}
	if !h.breakers["auto-sync"].isOpen() {
		h.breakers["auto-sync"].recordSuccess()
	}
}

// canSync fetches the base branches of a task, and reports whether they moved on
// and no unfinished git operation of the agent is in the way.
func (h *Handler) canSync(ctx context.Context, s *store.Store, t *store.Task) bool {
	if len(t.WorktreePaths) == 0 || !h.fetchBases(ctx, s, t) {
		return false
	}
	behind, err := h.commitsBehind(t)
	if err != nil {
		logger.Handler.Warn("a base branch cannot be compared", "task", t.ID, "error", err)
	}
	if behind == 0 {
		return false
	}
	unfinished, err := unfinishedInWorktrees(ctx, t)
	if err != nil {
		logger.Handler.Warn("a task is not synced, because the state of its worktrees cannot be read", "task", t.ID, "error", err)
	}
	return err == nil && !unfinished
}

// fetchBases fetches the repositories of a task and reports whether all of them
// answered. The task remembers when one did not, see mergesCleanly.
func (h *Handler) fetchBases(ctx context.Context, s *store.Store, t *store.Task) bool {
	for repo, worktree := range worktreesWithRemote(t) {
		if err := gitutil.FetchOrigin(repo); err != nil {
			logger.Handler.Warn("a repository could not be fetched", "task", t.ID, "repo", repo, "error", err)
			if err := s.RecordFetchFailure(ctx, t.ID, err.Error()); err != nil {
				logger.Handler.Warn("remember that a repository could not be fetched", "task", t.ID, "error", err)
			}
			return false
		}
		h.commitsBehindCache.invalidate(repo, worktree)
	}
	if err := s.ClearFetchFailure(ctx, t.ID); err != nil {
		logger.Handler.Warn("forget that a repository could not be fetched", "task", t.ID, "error", err)
	}
	return true
}

func (h *Handler) syncWaitingTask(ctx context.Context, s *store.Store, t *store.Task) {
	promoteMu.Lock()
	defer promoteMu.Unlock()
	fresh, err := s.GetTask(ctx, t.ID)
	if err != nil || fresh.Status != store.TaskStatusWaiting {
		return
	}
	if err := h.startSync(ctx, s, fresh, store.TriggerSync); err != nil {
		logger.Handler.Error("automation could not sync a task", "task", t.ID, "error", err)
		h.breakers["auto-sync"].recordFailure(&t.ID, err.Error())
		return
	}
	h.incAutoimplementAction("sync_watcher", "synced")
}
