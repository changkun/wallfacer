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
func (b *Board) StartAutoReview(ctx context.Context) {
	b.startWatcher(ctx, "auto-review", watcher.Config{
		Wake:        b.newResubscribingWakeSource(),
		Interval:    constants.AutoTestInterval, // same cadence as the auto-tester
		SettleDelay: constants.WatcherSettleDelay,
		Action:      b.tryAutoReview,
	})
}

// tryAutoReview starts a review of each waiting task that has none yet. A review
// takes minutes and is judged by the task as it was, so it holds no lock.
func (b *Board) tryAutoReview(ctx context.Context) {
	if !b.ReviewEnabled() || b.breakers["auto-review"].isOpen() {
		return
	}
	s := b.currentStore()
	for _, t := range s.ListWaitingTasksWithSession(ctx) {
		if !b.beginReview(t.ID) {
			continue
		}
		b.goBackground("review", func() {
			defer b.endReview(t.ID)
			if err := b.runReview(ctx, s, t); err != nil {
				logger.Handler.Warn("a review did not come to a result", "task", t.ID, "error", err)
			}
		})
	}
}
