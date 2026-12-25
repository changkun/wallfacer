// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"

	"latere.ai/x/pkg/watcher"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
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
// may have been missed while the server was down.
func (h *Handler) StartAutoRetrier(ctx context.Context) {
	retryAll := func(ctx context.Context) {
		h.forCurrentStore(func(s *store.Store, _ []string) {
			failed := s.ListTasksByStatus(ctx, store.TaskStatusFailed)
			for _, t := range failed {
				h.tryAutoRetry(ctx, s, t)
			}
		})
	}
	h.startWatcher(ctx, "auto-retry", watcher.Config{
		Wake:   h.newResubscribingWakeSource(),
		Init:   retryAll,
		Action: retryAll,
	})
}

// tryAutoRetry puts a failed task back in the backlog when a retry can help:
// its failure is of a passing kind, retries are left, and, after a crash,
// agents can be started at all.
func (h *Handler) tryAutoRetry(ctx context.Context, s *store.Store, task store.Task) {
	if !retryableCategories[task.FailureCategory] || h.breakers["auto-retry"].isOpen() {
		return
	}
	suppressed := ""
	switch {
	case task.AutoRetryCount >= constants.MaxAutoRetries:
		suppressed = "suppressed_max_count"
	case !store.IsAutoRetryEligible(task, task.FailureCategory):
		suppressed = "suppressed_budget"
	case task.FailureCategory == store.FailureCategoryContainerCrash && !h.runner.LaunchBreakerAllow():
		suppressed = "suppressed_circuit"
	}
	if suppressed != "" {
		logger.Handler.Info("failed task is not retried", "task", task.ID, "reason", suppressed,
			"category", task.FailureCategory, "auto_retry_count", task.AutoRetryCount)
		h.incAutoimplementAction("auto_retrier", suppressed)
		return
	}
	if err := s.AutoRetryTask(ctx, task.ID); err != nil {
		if errors.Is(err, store.ErrNoAutoRetryLeft) {
			return // the task changed since it was listed
		}
		logger.Handler.Error("auto-retry reset failed", "task", task.ID, "error", err)
		h.breakers["auto-retry"].recordFailure(&task.ID, err.Error())
		return
	}
	h.incAutoimplementAction("auto_retrier", "retried")
	h.breakers["auto-retry"].recordSuccess()
	h.insertEventOrLog(ctx, s, task.ID, store.EventTypeStateChange,
		store.NewStateChangeData(store.TaskStatusFailed, store.TaskStatusBacklog, store.TriggerAutoRetry, map[string]string{
			"failure_category": string(task.FailureCategory),
		}))
}
