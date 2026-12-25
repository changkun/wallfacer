// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/watcher"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// StartAutoPromoter starts tasks of the backlog whenever a task changed and
// there is room, and at the time that a task is scheduled for. The interval is
// for what no change announces.
func (h *Handler) StartAutoPromoter(ctx context.Context) {
	h.startWatcher(ctx, "auto-promote", watcher.Config{
		Wake:     h.newResubscribingWakeSource(),
		Interval: constants.AutoPromoteInterval,
		Action:   h.tryAutoPromote,
		Shutdown: h.stopScheduledPromote,
	})
}

// tryAutoPromote starts what can run: first the tasks whose test failed, which
// hear what the test said, then tasks of the backlog as long as there is room.
//
// Finding them can read the disk, so promoteMu is taken only afterwards. Each
// task is looked at again under the lock, because it can have changed meanwhile.
func (h *Handler) tryAutoPromote(ctx context.Context) {
	if !h.AutoimplementEnabled() || h.breakers["auto-promote"].isOpen() {
		return
	}
	s := h.currentStore()
	failed := h.findFailedTests(ctx, s)
	ready := h.findReadyTasks(ctx, s)
	if len(failed)+len(ready) == 0 {
		return
	}

	promoteMu.Lock()
	defer promoteMu.Unlock()
	started := h.replyToFailedTests(ctx, s, failed) + h.startReadyTasks(ctx, s, ready)
	if started == 0 {
		h.incAutoimplementPhase2Miss("auto_promoter")
	}
}

// failedTest reports whether a test sent the work of a task back and the agent
// has not heard of it.
func failedTest(t *store.Task) bool {
	return t.Status == store.TaskStatusWaiting && !t.IsTestRun && t.LastTestResult == "fail" &&
		t.PendingTestFeedback != "" && value(t.SessionID) != ""
}

func (h *Handler) findFailedTests(ctx context.Context, s *store.Store) []uuid.UUID {
	var found []uuid.UUID
	for _, t := range s.ListTasksByStatus(ctx, store.TaskStatusWaiting) {
		if !failedTest(&t) {
			continue
		}
		if t.TestFailCount >= constants.MaxTestFailRetries {
			h.recordOnce(ctx, s, t.ID, fmt.Sprintf(
				"The test failed %d times in a row, so automation does not go on. Reply to the agent to continue.", t.TestFailCount))
			continue
		}
		found = append(found, t.ID)
	}
	return found
}

// replyToFailedTests tells the agents what their tests said, and returns how
// many went on. The caller holds promoteMu.
func (h *Handler) replyToFailedTests(ctx context.Context, s *store.Store, tasks []uuid.UUID) (started int) {
	for _, id := range tasks {
		t, err := s.GetTask(ctx, id)
		if err != nil || !failedTest(t) || t.TestFailCount >= constants.MaxTestFailRetries {
			continue
		}
		if err := h.resumeWaitingTaskWithFeedbackLocked(ctx, s, t, t.PendingTestFeedback, store.TriggerFeedback,
			"The reply came from automation, because the test failed."); err != nil {
			h.promoteFailed(id, err)
			continue
		}
		h.incAutoimplementAction("auto_promoter", "resumed_failed_test")
		h.breakers["auto-promote"].recordSuccess()
		started++
	}
	return started
}

// hasRoom reports whether one more task may run.
func (h *Handler) hasRoom(s *store.Store) bool {
	return s.CountRegularInProgress() < h.maxConcurrentTasks()
}

// findReadyTasks returns the tasks of the backlog that can start, if there is
// room for any. The task that the longest chain of others waits for comes first.
func (h *Handler) findReadyTasks(ctx context.Context, s *store.Store) []uuid.UUID {
	if !h.hasRoom(s) {
		h.incAutoimplementAction("auto_promoter", "skipped_capacity")
		return nil
	}
	backlog := s.ListTasksByStatus(ctx, store.TaskStatusBacklog)
	h.promoteWhenDue(ctx, backlog)
	ready := slices.DeleteFunc(backlog, func(t store.Task) bool { return !h.canStart(ctx, s, &t) })

	ids := make([]uuid.UUID, len(ready))
	for i := range ready {
		ids[i] = ready[i].ID
	}
	scores := s.CriticalPathScores(ids)
	// The store lists by position and then by age, which decides between equals.
	slices.SortStableFunc(ids, func(a, b uuid.UUID) int { return cmp.Compare(scores[b], scores[a]) })
	return ids
}

// canStart reports whether a task is in the backlog and nothing holds it there.
// Routines are templates that their own engine runs.
func (h *Handler) canStart(ctx context.Context, s *store.Store, t *store.Task) bool {
	if t.Status != store.TaskStatusBacklog || t.IsRoutine() {
		return false
	}
	if !isDue(t) {
		h.incAutoimplementAction("auto_promoter", "skipped_scheduled")
		return false
	}
	if ok, err := s.AreDependenciesSatisfied(ctx, t.ID); err != nil || !ok {
		h.incAutoimplementAction("auto_promoter", "skipped_dependency")
		return false
	}
	// A chat is writing the prompt.
	if locked, chat := h.isTaskLockedByAgent(t.ID.String()); locked {
		h.incAutoimplementAction("auto_promoter", "skipped_locked")
		logger.Handler.Debug("a task does not start while a chat works on it", "task", t.ID, "thread", chat)
		return false
	}
	return true
}

func isDue(t *store.Task) bool {
	return t.ScheduledAt == nil || !time.Now().Before(*t.ScheduledAt)
}

// startReadyTasks starts tasks until there is no more room, and returns how many
// started. The caller holds promoteMu.
func (h *Handler) startReadyTasks(ctx context.Context, s *store.Store, tasks []uuid.UUID) (started int) {
	for _, id := range tasks {
		if !h.hasRoom(s) {
			h.incAutoimplementAction("auto_promoter", "skipped_capacity")
			return started
		}
		t, err := s.GetTask(ctx, id)
		if err != nil || !h.canStart(ctx, s, t) {
			continue
		}
		// While agents cannot be started, every task would fail at once and make
		// room for the next. The first agent after a pause is a trial, and no
		// other starts next to it.
		trial := h.runner.LaunchBreakerOpen()
		if !h.runner.LaunchBreakerAllow() {
			logger.Handler.Warn("no task is started, because agents cannot be started")
			return started
		}
		if err := h.startFromBacklog(ctx, s, t); err != nil {
			h.promoteFailed(id, err)
			continue
		}
		started++
		if trial {
			return started
		}
	}
	return started
}

func (h *Handler) startFromBacklog(ctx context.Context, s *store.Store, t *store.Task) error {
	if err := s.UpdateTaskStatus(ctx, t.ID, store.TaskStatusInProgress); err != nil {
		return err
	}
	h.insertEventOrLog(ctx, s, t.ID, store.EventTypeStateChange,
		store.NewStateChangeData(store.TaskStatusBacklog, store.TaskStatusInProgress, store.TriggerAutoPromote, nil))
	h.cascadeArchiveThreadsForTask(t.ID.String())
	session := value(t.SessionID)
	if t.FreshStart {
		session = ""
	}
	h.runner.RunBackground(t.ID, t.Prompt, session, false)
	h.incAutoimplementAction("auto_promoter", "promoted")
	h.breakers["auto-promote"].recordSuccess()
	return nil
}

func (h *Handler) promoteFailed(task uuid.UUID, err error) {
	logger.Handler.Error("automation could not start a task", "task", task, "error", err)
	h.breakers["auto-promote"].recordFailure(&task, err.Error())
}

// promoteWhenDue has the next scheduled task started at its time, instead of
// at the next round of the watcher after it.
func (h *Handler) promoteWhenDue(ctx context.Context, backlog []store.Task) {
	var next *time.Time
	for _, t := range backlog {
		if !t.IsRoutine() && !isDue(&t) && (next == nil || t.ScheduledAt.Before(*next)) {
			next = t.ScheduledAt
		}
	}
	if next == nil {
		return
	}
	h.scheduledPromoteMu.Lock()
	defer h.scheduledPromoteMu.Unlock()
	if h.scheduledPromoteTimer != nil {
		h.scheduledPromoteTimer.Stop()
	}
	h.scheduledPromoteTimer = time.AfterFunc(time.Until(*next), func() {
		h.goBackground("scheduled-promote", func() { h.tryAutoPromote(ctx) })
	})
}

func (h *Handler) stopScheduledPromote() {
	h.scheduledPromoteMu.Lock()
	defer h.scheduledPromoteMu.Unlock()
	if h.scheduledPromoteTimer != nil {
		h.scheduledPromoteTimer.Stop()
	}
}
