// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"

	"latere.ai/x/pkg/watcher"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/store"
)

// retryableCategories lists FailureCategory values that represent transient
// infrastructure errors that are safe to retry automatically.
var retryableCategories = map[store.FailureCategory]bool{
	store.FailureCategoryContainerCrash: true,
	store.FailureCategoryWorktree:       true,
	store.FailureCategorySyncError:      true,
}

// StartAutoRetrier subscribes to store change notifications and automatically
// retries tasks that failed with a transient infrastructure error category.
// It also runs a recovery scan on startup to pick up any failed tasks that
// may have been missed while the server was down, and looks at regular intervals:
// a breaker that lets agents start again changes nothing in the store.
func (b *Board) StartAutoRetrier(ctx context.Context) {
	retryAll := func(ctx context.Context) {
		s := b.store
		for _, t := range s.ListTasksByStatus(ctx, store.TaskStatusFailed) {
			b.tryAutoRetry(ctx, s, t)
		}
	}
	b.startWatcher(ctx, "auto-retry", watcher.Config{
		Wake:     b.store,
		Interval: constants.AutoPromoteInterval,
		Init:     retryAll,
		Action:   retryAll,
	})
}

// retries reports whether a failed task is tried again by itself. When it is not,
// although its failure is of a passing kind, suppressed says why.
func (b *Board) retries(task *store.Task) (yes bool, suppressed string) {
	switch {
	case task.HasLeft() || !retryableCategories[task.FailureCategory] || b.breakers["auto-retry"].isOpen() || !b.may(rules.Start):
		return false, ""
	case task.AutoRetryCount >= constants.MaxAutoRetries:
		return false, "suppressed_max_count"
	case !store.IsAutoRetryEligible(*task, task.FailureCategory):
		return false, "suppressed_budget"
	case task.FailureCategory == store.FailureCategoryContainerCrash && !b.runner.LaunchBreakerAllow():
		return false, "suppressed_circuit"
	}
	return true, ""
}

// tryAutoRetry puts a failed task back in the backlog when a retry can help:
// its failure is of a passing kind, retries are left, and, after a crash,
// agents can be started at all.
func (b *Board) tryAutoRetry(ctx context.Context, s *store.Store, task store.Task) {
	retries, suppressed := b.retries(&task)
	if suppressed != "" {
		// Not logged: a task without retries left is found again every minute.
		b.incAutoimplementAction("auto_retrier", suppressed)
	}
	if !retries {
		return
	}
	if err := s.AutoRetryTask(ctx, task.ID); err != nil {
		if errors.Is(err, store.ErrNoAutoRetryLeft) {
			return // the task changed since it was listed
		}
		logger.Handler.Error("auto-retry reset failed", "task", task.ID, "error", err)
		b.breakers["auto-retry"].recordFailure(&task.ID, err.Error())
		return
	}
	b.incAutoimplementAction("auto_retrier", "retried")
	b.breakers["auto-retry"].recordSuccess()
	b.insertEventOrLog(ctx, s, task.ID, store.EventTypeStateChange,
		store.NewStateChangeData(store.TaskStatusFailed, store.TaskStatusBacklog, store.TriggerAutoRetry, map[string]string{
			"failure_category": string(task.FailureCategory),
		}))
	b.cascadeUnarchiveThreadsForTask(task.ID.String())
}
