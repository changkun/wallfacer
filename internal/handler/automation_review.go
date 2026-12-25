// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"

	"latere.ai/x/pkg/watcher"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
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

// tryAutoReview starts a review of each waiting task that has none yet. A review
// takes minutes and is judged by the task as it was, so it holds no lock.
func (h *Handler) tryAutoReview(ctx context.Context) {
	if !h.ReviewEnabled() || h.breakers["auto-review"].isOpen() {
		return
	}
	s := h.currentStore()
	for _, t := range s.ListWaitingTasksWithSession(ctx) {
		if !h.beginReview(t.ID) {
			continue
		}
		h.goBackground("review", func() {
			defer h.endReview(t.ID)
			if err := h.runReview(ctx, s, t); err != nil {
				logger.Handler.Warn("a review did not come to a result", "task", t.ID, "error", err)
			}
		})
	}
}
