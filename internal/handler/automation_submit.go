// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/optional"
	"latere.ai/x/wallfacer/internal/pkg/watcher"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// startAutoSubmitter accepts work that is done when a task changed.
func (b *Board) startAutoSubmitter(ctx context.Context) {
	b.startWatcher(ctx, "auto-submit", watcher.Config{
		Wake:        b.store,
		Interval:    constants.AutoSubmitInterval,
		SettleDelay: constants.WatcherSettleDelay,
		Action:      b.tryAutoSubmit,
	})
}

// tryAutoSubmit accepts the work of waiting tasks that is done and free of conflicts, has no
// requirement that was not checked, and nothing that a person looks at first. Work behind its
// branch is accepted too: it is synced and checked again where it lands.
func (b *Board) tryAutoSubmit(ctx context.Context) {
	if !b.AutosubmitEnabled() || b.breakers["auto-submit"].isOpen() {
		return
	}
	for _, t := range b.store.ListTasksByStatus(ctx, store.TaskStatusWaiting) {
		b.submit(ctx, b.store, t.ID)
	}
}

// readyToSubmit reports whether automation may accept the work of a task: its agent has ended by
// itself, none of its parts is open, and no hook is against it. Work that was accepted and came
// back waits for the person, and so do the conflicts of a branch that an agent has resolved.
func (b *Board) readyToSubmit(t *store.Task) bool {
	return t.Status == store.TaskStatusWaiting && !t.HasLeft() && !isLeftToPerson(t) && !t.WaitsForAnswer() && t.Parts.Open() == 0 && t.Landing == nil && t.Syncs == nil &&
		optional.Value(t.StopReason) == "end_turn" && len(t.WorktreePaths) > 0 && len(missingTaskWorktrees(t)) == 0
}

// isLeftToPerson reports whether nothing follows by itself on the work of a waiting task,
// because its agent was cut off, a hook has not passed the work or its hooks are not allowed.
func isLeftToPerson(t *store.Task) bool {
	_, held := t.NotPassed()
	return held || t.HeldHooks != nil || t.IsCutOff()
}

// hasNoConflict reports whether no file in the worktrees of a task is in conflict. Files that
// are away had none, or they would have stayed.
func (h *Handler) hasNoConflict(ctx context.Context, t *store.Task) bool {
	for folder, worktree := range t.WorktreePaths {
		if (workcopy.Copy{Folder: folder, Dir: worktree}).State() == workcopy.Away {
			continue
		}
		files, err := gitbranch.Unmerged(ctx, worktree)
		if err != nil {
			logger.Handler.Warn("a task is not submitted, because its conflicts cannot be read", "task", t.ID, "worktree", worktree, "error", err)
			return false
		}
		if len(files) > 0 {
			h.incAutoimplementAction("auto_submitter", "skipped_conflict")
			return false
		}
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
	if !b.readyToSubmit(t) || t.Evidence.LacksSomething() || !b.needsNoLook(ctx, t) || !b.hasNoConflict(ctx, t) {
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
		b.breakers["auto-submit"].recordFailure(err.Error())
	}
	return false
}
