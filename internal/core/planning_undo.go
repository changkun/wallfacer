// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"log/slog"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
)

// TaskOfChat returns the task that a chat is about.
func (b *Board) TaskOfChat(threadID string) (uuid.UUID, bool) {
	mode, id := threadMode(b.Chats.Sessions(), threadID)
	task, err := uuid.Parse(id)
	return task, mode == ModeTask && err == nil
}

// CancelTasksOfRound cancels the tasks that an undone round had sent to the
// board. The round is in the history as undone, so one that fails is only logged.
func (b *Board) CancelTasksOfRound(ctx context.Context, s *store.Store, tasks []uuid.UUID) {
	for _, id := range tasks {
		if err := b.cancelLinkedTask(ctx, s, id.String()); err != nil {
			slog.Warn("undo: cancel the task of an undone dispatch", "task", id, "err", err)
		}
	}
}
