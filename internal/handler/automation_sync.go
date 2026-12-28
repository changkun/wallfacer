// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"

	"latere.ai/x/pkg/watcher"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gitremote"
	"latere.ai/x/wallfacer/internal/store"
)

// StartWaitingSyncWatcher looks at regular intervals for waiting tasks whose
// base branch moved on.
func (b *Board) StartWaitingSyncWatcher(ctx context.Context) {
	b.startWatcher(ctx, "waiting-sync", watcher.Config{
		Interval: constants.WaitingSyncInterval,
		Action:   b.checkAndSyncWaitingTasks,
	})
}

// checkAndSyncWaitingTasks rebases the waiting tasks that are behind their base
// branch, as if a person had pressed "Sync". No agent runs for it, so it does
// not wait for room.
func (b *Board) checkAndSyncWaitingTasks(ctx context.Context) {
	if !b.AutosyncEnabled() || b.breakers["auto-sync"].isOpen() {
		return
	}
	s := b.store
	fetched := map[string]error{}
	var behind []store.Task
	for _, t := range s.ListTasksByStatus(ctx, store.TaskStatusWaiting) {
		if b.canSync(ctx, s, &t, fetched) {
			behind = append(behind, t)
		}
		if ctx.Err() != nil {
			return
		}
	}
	for i := range behind {
		b.syncWaitingTask(ctx, s, &behind[i])
	}
	if !b.breakers["auto-sync"].isOpen() {
		b.breakers["auto-sync"].recordSuccess()
	}
}

// canSync fetches the base branches of a task, and reports whether they moved on
// and no unfinished git operation of the agent is in the way. Work in a pull
// request stays as it is: a push for this reason alone can take approvals back.
func (b *Board) canSync(ctx context.Context, s *store.Store, t *store.Task, fetched map[string]error) bool {
	if t.HasLeft() || t.IsOnHost() || t.IsCutOff() || len(t.WorktreePaths) == 0 || !b.fetchBases(ctx, s, t, fetched) {
		return false
	}
	behind, err := b.commitsBehind(ctx, t)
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
// answered. The task remembers when one did not, see mergesCleanly. What a remote
// has answered is in fetched, so that the other tasks of the repository do not ask it
// again.
func (h *Handler) fetchBases(ctx context.Context, s *store.Store, t *store.Task, fetched map[string]error) bool {
	for repo, worktree := range worktreesWithRemote(t) {
		err, asked := fetched[repo]
		if !asked {
			err = gitremote.Fetch(ctx, repo)
			if ctx.Err() != nil {
				return false // it was stopped, which says nothing about the remote
			}
			fetched[repo] = err
			if err != nil {
				logger.Handler.Warn("a repository could not be fetched", "repo", repo, "error", err)
			}
		}
		if err != nil {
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

func (b *Board) syncWaitingTask(ctx context.Context, s *store.Store, t *store.Task) {
	promoteMu.Lock()
	defer promoteMu.Unlock()
	fresh, err := s.GetTask(ctx, t.ID)
	if err != nil || fresh.Status != store.TaskStatusWaiting {
		return
	}
	if err := b.startSync(ctx, s, fresh, store.TriggerSync); err != nil {
		logger.Handler.Error("automation could not sync a task", "task", t.ID, "error", err)
		b.breakers["auto-sync"].recordFailure(&t.ID, err.Error())
		return
	}
	b.incAutoimplementAction("sync_watcher", "synced")
}
