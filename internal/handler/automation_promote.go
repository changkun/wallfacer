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
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/schedule"
	"latere.ai/x/wallfacer/internal/store"
)

// StartAutoPromoter starts tasks of the backlog whenever a task changed and
// there is room, and at the time that a task is scheduled for. The task can be of
// another board, because a task that ends makes room on the server for all of
// them. The interval is for what no change announces.
func (b *Board) StartAutoPromoter(ctx context.Context) {
	b.startWatcher(ctx, "auto-promote", watcher.Config{
		Wake:     b.boards.changed,
		Interval: constants.AutoPromoteInterval,
		Init:     b.tryAutoPromote, // what is left in the backlog from before the server started
		Action:   b.tryAutoPromote,
		Shutdown: b.stopScheduledPromote,
	})
}

// tryAutoPromote starts what can run: first the tasks whose test failed, which
// hear what the test said, then tasks of the backlog as long as there is room.
// While the switch is off, these are only the ones whose date has come.
//
// Finding them can read the disk, so promoteMu is taken only afterwards. Each
// task is looked at again under the lock, because it can have changed meanwhile.
func (b *Board) tryAutoPromote(ctx context.Context) {
	if b.breakers["auto-promote"].isOpen() {
		return
	}
	s := b.store
	var failed []uuid.UUID
	if b.AutoimplementEnabled() {
		b.deliver(ctx) // before the backlog, so that no conversation waits for new work
		failed = b.findFailedTests(ctx, s)
	}
	ready := b.findReadyTasks(ctx, s)
	if len(failed)+len(ready) == 0 {
		return
	}

	promoteMu.Lock()
	defer promoteMu.Unlock()
	started := b.replyToFailedTests(ctx, s, failed) + b.startReadyTasks(ctx, s, ready)
	if started == 0 && b.AutoimplementEnabled() {
		b.incAutoimplementPhase2Miss("auto_promoter")
	}
}

// failedTest reports whether a test sent the work of a task back and the agent
// has not heard of it.
func failedTest(t *store.Task) bool {
	return t.Status == store.TaskStatusWaiting && !t.HasLeft() && !t.IsOnHost() && t.LastTestResult == "fail" && value(t.SessionID) != "" &&
		slices.ContainsFunc(t.WaitingMessages(), func(m store.Message) bool { return m.About == store.AboutTest })
}

func (b *Board) findFailedTests(ctx context.Context, s *store.Store) []uuid.UUID {
	var found []uuid.UUID
	for _, t := range s.ListTasksByStatus(ctx, store.TaskStatusWaiting) {
		if !failedTest(&t) || !b.isFree(&t) {
			continue
		}
		if t.TestFailCount >= constants.MaxTestFailRetries {
			b.recordOnce(ctx, s, t.ID, fmt.Sprintf(
				"The test failed %d times in a row, so automation does not go on. Write to the agent to continue.", t.TestFailCount))
			continue
		}
		found = append(found, t.ID)
	}
	return found
}

// replyToFailedTests tells the agents what their tests said, and returns how
// many went on. The caller holds promoteMu.
func (b *Board) replyToFailedTests(ctx context.Context, s *store.Store, tasks []uuid.UUID) (started int) {
	for _, id := range tasks {
		goesOn, err := s.Wake(ctx, id, func(t *store.Task) bool {
			return failedTest(t) && t.TestFailCount < constants.MaxTestFailRetries
		})
		if err != nil {
			b.promoteFailed(id, err)
			continue
		}
		if !goesOn {
			continue
		}
		b.insertEventOrLog(ctx, s, id, store.EventTypeSystem, map[string]string{
			"result": "Automation sent the agent what the test said.",
		})
		b.runner.RunBackground(id)
		b.incAutoimplementAction("auto_promoter", "resumed_failed_test")
		b.breakers["auto-promote"].recordSuccess()
		started++
	}
	return started
}

// hasRoom reports whether one more task of the board may run.
func (b *Board) hasRoom(s *store.Store) bool {
	return s.CountRegularInProgress() < b.maxConcurrentTasks()
}

// findReadyTasks returns the tasks of the backlog that can start, if there is
// room for any. The task that the longest chain of others waits for comes first.
func (b *Board) findReadyTasks(ctx context.Context, s *store.Store) []uuid.UUID {
	if !b.hasRoom(s) {
		b.incAutoimplementAction("auto_promoter", "skipped_capacity")
		return nil
	}
	backlog := s.ListTasksByStatus(ctx, store.TaskStatusBacklog)
	b.promoteWhenDue(ctx, backlog)
	ready := slices.DeleteFunc(backlog, func(t store.Task) bool { return !b.canStart(ctx, s, &t) })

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
func (b *Board) canStart(ctx context.Context, s *store.Store, t *store.Task) bool {
	if t.Status != store.TaskStatusBacklog || t.IsRoutine() {
		return false
	}
	if !b.isFree(t) {
		b.incAutoimplementAction("auto_promoter", "skipped_rule")
		return false
	}
	if !isDue(t) {
		b.incAutoimplementAction("auto_promoter", "skipped_scheduled")
		return false
	}
	if !b.startsByItself(t) {
		return false
	}
	if ok, err := s.AreDependenciesSatisfied(ctx, t.ID); err != nil || !ok {
		b.incAutoimplementAction("auto_promoter", "skipped_dependency")
		return false
	}
	if b.isHeldByTeam(t) {
		b.incAutoimplementAction("auto_promoter", "skipped_team")
		return false
	}
	// A chat is writing the prompt.
	if locked, chat := b.isTaskLockedByAgent(t.ID.String()); locked {
		b.incAutoimplementAction("auto_promoter", "skipped_locked")
		logger.Handler.Debug("a task does not start while a chat works on it", "task", t.ID, "thread", chat)
		return false
	}
	return true
}

// startsByItself reports whether no person is needed to start a task of the backlog, now or
// at its date.
func (b *Board) startsByItself(t *store.Task) bool {
	return b.AutoimplementEnabled() || dateCounts(t) && b.may(rules.Start)
}

func isDue(t *store.Task) bool {
	return t.ScheduledAt == nil || !time.Now().Before(*t.ScheduledAt)
}

// dateLasts is how long a task still starts by itself after its date, for a computer
// that was off then. Later, nobody expects it.
const dateLasts = 12 * time.Hour

// dateCounts reports whether a task has a date that starts it, now or later, without
// the switch: who gave it the date has decided that it starts.
func dateCounts(t *store.Task) bool {
	return t.ScheduledAt != nil && time.Since(*t.ScheduledAt) < dateLasts
}

// startReadyTasks starts tasks until there is no more room, on the board or on the
// server, and returns how many started. The caller holds promoteMu.
func (b *Board) startReadyTasks(ctx context.Context, s *store.Store, tasks []uuid.UUID) (started int) {
	var t *store.Task
	started, full := b.whileRoom(tasks, func(id uuid.UUID) bool {
		var err error
		t, err = s.GetTask(ctx, id)
		return err == nil && b.canStart(ctx, s, t)
	}, func(id uuid.UUID) error {
		if err := b.startFromBacklog(ctx, s, t, store.TriggerAutoPromote); err != nil {
			b.promoteFailed(id, err)
			return err
		}
		b.incAutoimplementAction("auto_promoter", "promoted")
		b.breakers["auto-promote"].recordSuccess()
		return nil
	})
	if full {
		b.incAutoimplementAction("auto_promoter", "skipped_capacity")
	}
	return started
}

// whileRoom starts the tasks that are still ready until there is no more room, on
// the board or on the server. It returns how many started, and whether the room
// was the reason that no more did. The caller holds promoteMu.
func (b *Board) whileRoom(tasks []uuid.UUID, ready func(uuid.UUID) bool, start func(uuid.UUID) error) (started int, full bool) {
	for _, id := range tasks {
		if !b.hasRoom(b.store) || !b.serverHasRoom() {
			return started, true
		}
		if !ready(id) {
			continue
		}
		// While agents cannot be started, every task would fail at once and make
		// room for the next. The first agent after a pause is a trial, and no
		// other starts next to it.
		trial := b.runner.LaunchBreakerOpen()
		if !b.runner.LaunchBreakerAllow() {
			logger.Handler.Warn("no task is started, because agents cannot be started")
			return started, false
		}
		if start(id) != nil {
			continue
		}
		started++
		if trial {
			return started, false
		}
	}
	return started, false
}

func (b *Board) promoteFailed(task uuid.UUID, err error) {
	logger.Handler.Error("automation could not start a task", "task", task, "error", err)
	b.breakers["auto-promote"].recordFailure(&task, err.Error())
}

// promoteWhenDue has the next scheduled task started at its time, instead of
// at the next round of the watcher after it.
func (b *Board) promoteWhenDue(ctx context.Context, backlog []store.Task) {
	var next *time.Time
	for _, t := range backlog {
		if !t.IsRoutine() && !isDue(&t) && (next == nil || t.ScheduledAt.Before(*next)) {
			next = t.ScheduledAt
		}
	}
	if next == nil {
		return
	}
	b.scheduledPromoteMu.Lock()
	defer b.scheduledPromoteMu.Unlock()
	if b.scheduledPromoteTimer != nil {
		b.scheduledPromoteTimer.Stop()
	}
	b.scheduledPromoteTimer = schedule.Clock{}.At(*next, func() {
		b.goBackground("scheduled-promote", func() { b.tryAutoPromote(ctx) })
	})
}

func (b *Board) stopScheduledPromote() {
	b.scheduledPromoteMu.Lock()
	defer b.scheduledPromoteMu.Unlock()
	if b.scheduledPromoteTimer != nil {
		b.scheduledPromoteTimer.Stop()
	}
}
