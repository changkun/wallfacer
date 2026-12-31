// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"log/slog"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/store"
)

// undoTaskPrompt gives a task the prompt it had before the newest round of the
// chat that was not undone yet, and returns the number of that round.
func undoTaskPrompt(ctx context.Context, s *store.Store, id uuid.UUID, threadID string) (int, error) {
	rounds, err := core.PromptRounds(ctx, s, id)
	if err != nil {
		return 0, err
	}
	for _, round := range slices.Backward(rounds) {
		if round.ThreadID != threadID || round.Undone {
			continue
		}
		if _, _, err := s.UpdateTaskPromptDirect(ctx, id, round.PrevPrompt); err != nil {
			return 0, err
		}
		event := store.NewPromptRoundRevertEvent(threadID, round.Round)
		if err := s.InsertEvent(ctx, id, store.EventTypePromptRoundRevert, event); err != nil {
			slog.Warn("chat: record an undone round; the next undo finds it again", "task", id, "err", err)
		}
		return round.Round, nil
	}
	return 0, agentsession.ErrNothingToUndo
}
