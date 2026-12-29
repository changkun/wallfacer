// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"

	"github.com/google/uuid"
	"latere.ai/x/pkg/watcher"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// StartAutoTester tests the work of waiting tasks when a task changed, also one of
// another board, see StartAutoPromoter.
func (b *Board) StartAutoTester(ctx context.Context) {
	b.startWatcher(ctx, "auto-test", watcher.Config{
		Wake:        b.boards.changed,
		Interval:    constants.AutoTestInterval,
		SettleDelay: constants.WatcherSettleDelay,
		Action:      b.tryAutoTest,
	})
}

// tryAutoTest tests the work of waiting tasks that has no verdict and is up to
// date. Tests have a limit of their own and do not take the place of tasks.
//
// Git is asked before promoteMu is taken. A task that has changed since then is left
// for the next pass, because the prompt of the test is about the work as it was.
func (b *Board) tryAutoTest(ctx context.Context) {
	if !b.AutotestEnabled() || b.breakers["auto-test"].isOpen() {
		return
	}
	s := b.store
	prompts := map[uuid.UUID]string{}
	var untested []store.Task
	for _, t := range s.ListTasksByStatus(ctx, store.TaskStatusWaiting) {
		if !b.needsTest(&t) || !b.upToDate(ctx, &t) {
			continue
		}
		prompt, err := b.testPrompt(ctx, &t, t.Criteria)
		if err != nil {
			logger.Handler.Warn("a task is not tested, because its changes cannot be read", "task", t.ID, "error", err)
			continue
		}
		prompts[t.ID] = prompt
		untested = append(untested, t)
	}
	if len(untested) == 0 {
		return
	}

	promoteMu.Lock()
	defer promoteMu.Unlock()
	started := 0
	for _, t := range untested {
		if s.CountTestsInProgress() >= b.maxTestConcurrentTasks() || !b.serverHasRoom() {
			b.incAutoimplementAction("auto_tester", "skipped_capacity")
			break
		}
		if b.unchanged(ctx, &t) != nil {
			continue
		}
		if err := b.startTest(ctx, s, t.ID, prompts[t.ID], store.TriggerAutoTest); err != nil {
			logger.Handler.Error("automation could not start a test", "task", t.ID, "error", err)
			b.breakers["auto-test"].recordFailure(&t.ID, err.Error())
			continue
		}
		b.incAutoimplementAction("auto_tester", "tested")
		started++
	}
	if started == 0 {
		b.incAutoimplementPhase2Miss("auto_tester")
	}
	if !b.breakers["auto-test"].isOpen() {
		b.breakers["auto-test"].recordSuccess()
	}
}

// needsTest reports whether a waiting task has work that nobody has judged. A
// review takes the place of the test.
func (b *Board) needsTest(t *store.Task) bool {
	return t.Status == store.TaskStatusWaiting && !t.HasLeft() && !t.IsOnHost() && !t.IsCutOff() && t.LastTestResult == "" && !t.IsTestRun && !t.WaitsForAnswer() &&
		!b.reviewSupersedesTest(t) && len(t.WorktreePaths) > 0 && len(missingTaskWorktrees(t)) == 0
}
