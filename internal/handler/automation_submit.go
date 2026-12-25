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
)

// StartAutoSubmitter finishes verified tasks when a task changed.
func (h *Handler) StartAutoSubmitter(ctx context.Context) {
	h.startWatcher(ctx, "auto-submit", watcher.Config{
		Wake:        h.newResubscribingWakeSource(),
		Interval:    constants.AutoSubmitInterval,
		SettleDelay: constants.WatcherSettleDelay,
		Action:      h.tryAutoSubmit,
	})
}

// tryAutoSubmit commits the work of waiting tasks that is verified, up to date
// and free of conflicts.
//
// Git is asked before promoteMu is taken, and each task is looked at again
// under the lock. A person who replies to a task holds the same lock, so their
// reply never meets a commit that removes the worktrees.
func (h *Handler) tryAutoSubmit(ctx context.Context) {
	if !h.AutosubmitEnabled() || h.breakers["auto-submit"].isOpen() {
		return
	}
	s := h.currentStore()
	var verified []uuid.UUID
	for _, t := range s.ListTasksByStatus(ctx, store.TaskStatusWaiting) {
		if ready, _ := h.readyToSubmit(&t); ready && h.upToDate(&t) && h.mergesCleanly(&t) {
			verified = append(verified, t.ID)
		}
	}
	if len(verified) == 0 {
		return
	}

	promoteMu.Lock()
	defer promoteMu.Unlock()
	submitted := 0
	for _, id := range verified {
		if h.submit(ctx, s, id) {
			submitted++
		}
	}
	if submitted == 0 {
		h.incAutoimplementPhase2Miss("auto_submitter")
	}
	if !h.breakers["auto-submit"].isOpen() {
		h.breakers["auto-submit"].recordSuccess()
	}
}

// readyToSubmit reports whether automation may finish the task, and whether it
// does so without a test. With reviews switched on, only a clean review counts.
// Otherwise the test has to pass, or, with tests switched off as well, the agent
// has to have ended its turn by itself.
func (h *Handler) readyToSubmit(t *store.Task) (ready, untested bool) {
	if t.Status != store.TaskStatusWaiting || t.IsTestRun || len(t.WorktreePaths) == 0 || len(missingTaskWorktrees(t)) > 0 {
		return false, false
	}
	if h.reviewSupersedesTest(t) {
		return t.ReviewOutcome == store.ReviewClean, false
	}
	if t.LastTestResult == "" && value(t.StopReason) == "end_turn" && !h.AutotestEnabled() {
		return true, true
	}
	return t.LastTestResult == "pass", false
}

// mergesCleanly reports whether no file of a task is in conflict, and whether
// the remotes answered lately: without them a task only looks up to date.
func (h *Handler) mergesCleanly(t *store.Task) bool {
	remote := worktreesWithRemote(t)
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

// submit commits the work of a task if it is still ready, and reports whether it
// did. The caller holds promoteMu.
func (h *Handler) submit(ctx context.Context, s *store.Store, id uuid.UUID) bool {
	t, err := s.GetTask(ctx, id)
	if err != nil {
		return false // it was deleted
	}
	ready, untested := h.readyToSubmit(t)
	if !ready {
		return false
	}
	if untested {
		h.insertEventOrLog(ctx, s, id, store.EventTypeSystem, map[string]string{
			"result": "Automation finishes the task without a test, because tests are switched off.",
		})
	}
	if err := h.startCommit(ctx, s, t, store.TriggerAutoSubmit); err != nil {
		logger.Handler.Error("automation could not submit a task", "task", id, "error", err)
		h.breakers["auto-submit"].recordFailure(&id, err.Error())
		return false
	}
	h.incAutoimplementAction("auto_submitter", "submitted")
	return true
}
