// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/gitutil"
	"latere.ai/x/pkg/watcher"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

// StartAutoSubmitter accepts work that is done when a task changed.
func (b *Board) StartAutoSubmitter(ctx context.Context) {
	b.startWatcher(ctx, "auto-submit", watcher.Config{
		Wake:        b.store,
		Interval:    constants.AutoSubmitInterval,
		SettleDelay: constants.WatcherSettleDelay,
		Action:      b.tryAutoSubmit,
	})
}

// tryAutoSubmit accepts the work of waiting tasks that is done, up to date
// and free of conflicts, has no requirement that was not checked, and nothing that a person
// looks at first.
func (b *Board) tryAutoSubmit(ctx context.Context) {
	if !b.AutosubmitEnabled() || b.breakers["auto-submit"].isOpen() {
		return
	}
	for _, t := range b.store.ListTasksByStatus(ctx, store.TaskStatusWaiting) {
		b.submit(ctx, b.store, t.ID)
	}
}

// readyToSubmit reports whether automation may accept the work of a task: its agent has ended by
// itself, and no hook is against it. Work that was accepted and came back waits for the person.
func (b *Board) readyToSubmit(t *store.Task) bool {
	return t.Status == store.TaskStatusWaiting && !t.HasLeft() && !isLeftToPerson(t) && !t.WaitsForAnswer() && t.Landing == nil &&
		value(t.StopReason) == "end_turn" && len(t.WorktreePaths) > 0 && len(missingTaskWorktrees(t)) == 0
}

// isLeftToPerson reports whether nothing follows by itself on the work of a waiting task,
// because its agent was cut off, a hook has not passed the work or its hooks are not allowed.
func isLeftToPerson(t *store.Task) bool {
	_, held := t.NotPassed()
	return held || t.HeldHooks != nil || t.IsCutOff()
}

// mergesCleanly reports whether no file of a task is in conflict, and whether
// the remotes answered lately: without them a task only looks up to date.
func (h *Handler) mergesCleanly(ctx context.Context, t *store.Task) bool {
	remote := worktreesWithRemote(ctx, t)
	for _, worktree := range remote {
		conflict, err := gitutil.HasConflicts(worktree)
		if err != nil {
			logger.Handler.Warn("a task is not submitted, because its conflicts cannot be read", "task", t.ID, "worktree", worktree, "error", err)
			return false
		}
		if conflict {
			h.incAutoimplementAction("auto_submitter", "skipped_conflict")
			return false
		}
	}
	if len(remote) > 0 && t.LastFetchErrorAt != nil && time.Since(*t.LastFetchErrorAt) < constants.FetchErrorGracePeriod {
		h.incAutoimplementAction("auto_submitter", "skipped_stale_fetch")
		return false
	}
	return true
}

// submit accepts the work of a task if it is ready, and reports whether it did. What git says
// is about the work as it was, so a task that has changed since then is left for the next
// pass.
func (b *Board) submit(ctx context.Context, s *store.Store, id uuid.UUID) bool {
	t, err := s.GetTask(ctx, id)
	if err != nil {
		return false // it was deleted
	}
	if !b.readyToSubmit(t) || t.Evidence.LacksSomething() || !b.needsNoLook(ctx, t) || !b.upToDate(ctx, t) || !b.mergesCleanly(ctx, t) {
		return false
	}
	switch err := b.work.Accept(ctx, t, store.Acceptance{By: store.TriggerAutoSubmit}); {
	case err == nil:
		b.incAutoimplementAction("auto_submitter", "submitted")
		if !b.breakers["auto-submit"].isOpen() { // another task of this pass can have failed
			b.breakers["auto-submit"].recordSuccess()
		}
		return true
	case work.IsRefusal(err):
		b.incAutoimplementPhase2Miss("auto_submitter")
	default:
		logger.Handler.Error("automation could not submit a task", "task", id, "error", err)
		b.breakers["auto-submit"].recordFailure(&id, err.Error())
	}
	return false
}
