// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"

	"latere.ai/x/pkg/watcher"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// StartAutoReview subscribes to store change notifications and fires tryAutoReview
// each tick so review verification runs automatically for waiting tasks when the
// toggle is enabled.
func (h *Handler) StartAutoReview(ctx context.Context) {
	h.startWatcher(ctx, "auto-review", watcher.Config{
		Wake:        h.newResubscribingWakeSource(),
		Interval:    constants.AutoTestInterval, // same cadence as the auto-tester
		SettleDelay: constants.WatcherSettleDelay,
		Action:      h.tryAutoReview,
	})
}

// reviewCandidate pairs a waiting task with the store that owns it, captured at
// scan time. The owning store is threaded through to the completion write so a
// workspace-group switch during the multi-minute run cannot redirect the
// result to a different store (which would silently drop it).
type reviewCandidate struct {
	task  store.Task
	store *store.Store
}

// tryAutoReview scans all waiting tasks that have a SessionID and have not yet
// an outcome of a review, then fires a goroutine for
// each that is not already running and fits within maxConcurrentReview. Does
// nothing when review is disabled or its circuit breaker is open.
func (h *Handler) tryAutoReview(ctx context.Context) {
	if !h.ReviewEnabled() {
		return
	}
	if h.breakers["auto-review"].isOpen() {
		return
	}

	var candidates []reviewCandidate
	h.forCurrentStore(func(s *store.Store, _ []string) {
		for _, t := range s.ListWaitingTasksWithSession(ctx) {
			candidates = append(candidates, reviewCandidate{task: t, store: s})
		}
	})

	for _, c := range candidates {
		if !h.beginReview(c.task.ID) {
			continue
		}
		h.goBackground("review", func() {
			defer h.endReview(c.task.ID)
			if err := h.runReview(ctx, c.store, c.task); err != nil {
				logger.Handler.Warn("review: verification run failed",
					"task", c.task.ID, "error", err)
			}
		})
	}
}
