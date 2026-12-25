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

// StartAutoTester tests the work of waiting tasks when a task changed.
func (h *Handler) StartAutoTester(ctx context.Context) {
	h.startWatcher(ctx, "auto-test", watcher.Config{
		Wake:        h.newResubscribingWakeSource(),
		Interval:    constants.AutoTestInterval,
		SettleDelay: constants.WatcherSettleDelay,
		Action:      h.tryAutoTest,
	})
}

// tryAutoTest tests the work of waiting tasks that has no verdict and is up to
// date. Tests have a limit of their own and do not take the place of tasks.
//
// Git is asked before promoteMu is taken, and each task is looked at again
// under the lock.
func (h *Handler) tryAutoTest(ctx context.Context) {
	if !h.AutotestEnabled() || h.breakers["auto-test"].isOpen() {
		return
	}
	s := h.currentStore()
	prompts := map[uuid.UUID]string{}
	var untested []uuid.UUID
	for _, t := range s.ListTasksByStatus(ctx, store.TaskStatusWaiting) {
		if !h.needsTest(&t) || !h.upToDate(&t) {
			continue
		}
		prompt, err := h.testPrompt(ctx, &t, t.Criteria)
		if err != nil {
			logger.Handler.Warn("a task is not tested, because its changes cannot be read", "task", t.ID, "error", err)
			continue
		}
		prompts[t.ID] = prompt
		untested = append(untested, t.ID)
	}
	if len(untested) == 0 {
		return
	}

	promoteMu.Lock()
	defer promoteMu.Unlock()
	started := 0
	for _, id := range untested {
		if s.CountTestsInProgress() >= h.maxTestConcurrentTasks() {
			h.incAutoimplementAction("auto_tester", "skipped_capacity")
			break
		}
		if t, err := s.GetTask(ctx, id); err != nil || !h.needsTest(t) {
			continue
		}
		if err := h.startTest(ctx, s, id, prompts[id], store.TriggerAutoTest); err != nil {
			logger.Handler.Error("automation could not start a test", "task", id, "error", err)
			h.breakers["auto-test"].recordFailure(&id, err.Error())
			continue
		}
		h.incAutoimplementAction("auto_tester", "tested")
		started++
	}
	if started == 0 {
		h.incAutoimplementPhase2Miss("auto_tester")
	}
	if !h.breakers["auto-test"].isOpen() {
		h.breakers["auto-test"].recordSuccess()
	}
}

// needsTest reports whether a waiting task has work that nobody has judged. A
// review takes the place of the test.
func (h *Handler) needsTest(t *store.Task) bool {
	return t.Status == store.TaskStatusWaiting && t.LastTestResult == "" && !t.IsTestRun &&
		!h.reviewSupersedesTest(t) && len(t.WorktreePaths) > 0 && len(missingTaskWorktrees(t)) == 0
}
