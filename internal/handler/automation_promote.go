// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"errors"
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
	"latere.ai/x/wallfacer/internal/work"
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
// While the switch is off, these are only the ones that a person has queued or whose date has
// come.
//
// Finding them can read the disk, so each is looked at again when it is to start.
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
	started := b.replyToFailedTests(ctx, failed) + b.startReadyTasks(ctx, s, ready)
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
		if !failedTest(&t) {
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
// many went on.
func (b *Board) replyToFailedTests(ctx context.Context, tasks []uuid.UUID) (started int) {
	for _, id := range tasks {
		err := b.work.GoOn(ctx, id, "Automation sent the agent what the test said.", func(t *store.Task) bool {
			return failedTest(t) && t.TestFailCount < constants.MaxTestFailRetries
		})
		if b.promoted(id, err, "resumed_failed_test") {
			started++
		}
	}
	return started
}

// findReadyTasks returns the tasks of the backlog that can start, if there is
// room for any. The ones that a person has started come first, in the order in which they did.
// Of the others it is the task that the longest chain of others waits for.
func (b *Board) findReadyTasks(ctx context.Context, s *store.Store) []uuid.UUID {
	if !b.work.HasRoom() {
		b.incAutoimplementAction("auto_promoter", "skipped_capacity")
		return nil
	}
	backlog := s.ListTasksByStatus(ctx, store.TaskStatusBacklog)
	b.promoteWhenDue(ctx, backlog)
	slices.SortStableFunc(backlog, func(a, b store.Task) int { return value(a.QueuedAt).Compare(value(b.QueuedAt)) })
	var queued, ids []uuid.UUID
	for _, t := range backlog {
		switch {
		case !b.canStart(ctx, s, &t):
		case t.QueuedAt != nil:
			queued = append(queued, t.ID)
		default:
			ids = append(ids, t.ID)
		}
	}
	switch {
	case len(ids) == 0:
		b.startsHeld.Store(nil)
	case b.holdsNewWork(ctx): // it would only wait with its place taken
		b.incAutoimplementAction("auto_promoter", "skipped_hooks")
		return queued
	}
	scores := s.CriticalPathScores(ids)
	// The store lists by position and then by age, which decides between equals.
	slices.SortStableFunc(ids, func(a, b uuid.UUID) int { return cmp.Compare(scores[b], scores[a]) })
	return append(queued, ids...)
}

// canStart reports whether a task is in the backlog and nothing holds it there.
// Routines are templates that their own engine runs.
func (b *Board) canStart(ctx context.Context, s *store.Store, t *store.Task) bool {
	if t.Status != store.TaskStatusBacklog || t.IsRoutine() {
		return false
	}
	if t.QueuedAt == nil && !b.isReady(ctx, s, t) {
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

// isReady reports whether it is time for a task that no person has started. One who starts a
// task has decided about its date and about what it depends on.
func (b *Board) isReady(ctx context.Context, s *store.Store, t *store.Task) bool {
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
	return true
}

// startsByItself reports whether no person is needed to start a task of the backlog, now or
// at its date, or when there is room for one that a person has started.
func (b *Board) startsByItself(t *store.Task) bool {
	return t.QueuedAt != nil || b.AutoimplementEnabled() || dateCounts(t) && b.may(rules.Start)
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
// server, and returns how many started.
func (b *Board) startReadyTasks(ctx context.Context, s *store.Store, tasks []uuid.UUID) (started int) {
	started, full := b.whileRoom(tasks, func(id uuid.UUID) error {
		err := b.work.Start(ctx, id, store.TriggerAutoPromote, func(t *store.Task) bool { return b.canStart(ctx, s, t) })
		b.promoted(id, err, "promoted")
		return err
	})
	if full {
		b.incAutoimplementAction("auto_promoter", "skipped_capacity")
	}
	return started
}

// whileRoom starts tasks one after the other until there is no room for the next, on the
// board or on the server. It returns how many started, and whether the room was the reason
// that no more did.
func (b *Board) whileRoom(tasks []uuid.UUID, start func(uuid.UUID) error) (started int, full bool) {
	for _, id := range tasks {
		// While agents cannot be started, every task would fail at once and make
		// room for the next. The first agent after a pause is a trial, and no
		// other starts next to it.
		trial := b.runner.LaunchBreakerOpen()
		err := start(id)
		if _, noRoom := errors.AsType[*work.NoRoomError](err); noRoom {
			return started, true
		}
		switch {
		case errors.Is(err, work.ErrNoAgents):
			logger.Handler.Warn("no task is started, because agents cannot be started")
			return started, false
		case err != nil:
			continue // the next one can start all the same
		}
		started++
		if trial {
			return started, false
		}
	}
	return started, false
}

// promoted counts a task that the automation has put to work, or that it could not.
func (b *Board) promoted(task uuid.UUID, err error, as string) bool {
	switch {
	case err == nil:
		b.incAutoimplementAction("auto_promoter", as)
		b.breakers["auto-promote"].recordSuccess()
	case !work.IsRefusal(err):
		logger.Handler.Error("automation could not start a task", "task", task, "error", err)
		b.breakers["auto-promote"].recordFailure(&task, err.Error())
	}
	return err == nil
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
