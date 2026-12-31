// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/pkg/gitcommit"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failChatNothingToUndo = newFailure(http.StatusConflict, "chat_nothing_to_undo",
		"There is nothing to undo in this chat.")
	failChatUndoConflict = newFailure(http.StatusConflict, "chat_undo_conflict",
		"This change cannot be undone, because its specs have changed since.")
	failChatUndoStashed = newFailure(http.StatusConflict, "chat_undo_edits_stashed",
		"The change is undone. Your uncommitted edits conflicted with it and are in the git stash.")
	failChatNotUndone = newFailure(http.StatusInternalServerError, "chat_not_undone",
		"The change could not be undone. See the server log.")
)

//ts:export ChatUndoResult
type undoResponse struct {
	Round         int      `json:"round"`
	Summary       string   `json:"summary"`
	FilesReverted []string `json:"files_reverted"`
	Workspace     string   `json:"workspace"`
}

//ts:export ChatPromptUndoResult
type undoPromptResponse struct {
	RevertedRound int      `json:"reverted_round"`
	ThreadID      string   `json:"thread_id"`
	Mode          chatMode `json:"mode"` // always "task"
}

// UndoPlanningRound takes back the last change of a chat that still applies: the
// commit of its specs, or the prompt of its task (POST …/agent/undo).
// ?thread= names the chat, else it is the active one.
func (b *Board) UndoPlanningRound(w http.ResponseWriter, r *http.Request) {
	if b.chatsNotOpened(w, r) {
		return
	}
	s := b.store
	threadID := b.threadIDFromRequest(r)
	if task, pinned := b.taskOfChat(threadID); pinned {
		round, refused := undoPromptRound(r.Context(), s, threadID, task)
		if refused != nil {
			refused.answer(w, r)
			return
		}
		reply.JSON(w, http.StatusOK, undoPromptResponse{RevertedRound: round, ThreadID: threadID, Mode: modeTask})
		return
	}
	places := b.specPlaces()
	defer b.sharesSpecs(r.Context(), places)()
	undone, err := agentsession.UndoRound(r.Context(), places, threadID)
	stashed := errors.Is(err, gitcommit.ErrEditsStashed)
	if err == nil || stashed {
		b.cancelTasksOfRound(r.Context(), s, undone.Tasks)
	}
	details := map[string]any{"workspace": undone.Workspace, "round": undone.Round}
	switch {
	case stashed:
		failWith(w, r, failChatUndoStashed, err, details)
	case errors.Is(err, agentsession.ErrNothingToUndo):
		fail(w, r, failChatNothingToUndo, nil)
	case errors.Is(err, gitcommit.ErrConflict):
		failWith(w, r, failChatUndoConflict, err, details)
	case err != nil:
		failWith(w, r, failChatNotUndone, err, details)
	default:
		reply.JSON(w, http.StatusOK, undoResponse{
			Round:         undone.Round,
			Summary:       undone.Summary,
			FilesReverted: undone.Files,
			Workspace:     undone.Workspace,
		})
	}
}

// taskOfChat returns the task that a chat is about.
func (b *Board) taskOfChat(threadID string) (uuid.UUID, bool) {
	mode, id := threadMode(b.agentSession.Sessions(), threadID)
	task, err := uuid.Parse(id)
	return task, mode == modeTask && err == nil
}

// cancelTasksOfRound cancels the tasks that an undone round had sent to the
// board. The round is in the history as undone, so one that fails is only logged.
func (b *Board) cancelTasksOfRound(ctx context.Context, s *store.Store, tasks []uuid.UUID) {
	for _, id := range tasks {
		if err := b.cancelLinkedTask(ctx, s, id.String()); err != nil {
			slog.Warn("undo: cancel the task of an undone dispatch", "task", id, "err", err)
		}
	}
}

// undoPromptRound takes back the last change that a chat made to the prompt of its task, and
// returns which round of the chat that was.
func undoPromptRound(ctx context.Context, s *store.Store, threadID string, task uuid.UUID) (int, *refusal) {
	round, err := undoTaskPrompt(ctx, s, task, threadID)
	if errors.Is(err, agentsession.ErrNothingToUndo) {
		return 0, &refusal{failure: failChatNothingToUndo}
	}
	if err != nil {
		if refused := promptRefusal(ctx, s, task.String()); refused != nil {
			return 0, refused
		}
		return 0, &refusal{failure: failChatNotUndone, cause: err}
	}
	return round, nil
}
