// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/pkg/gitcommit"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failChatNothingToUndo = failure.New(failure.Conflict, "chat_nothing_to_undo",
		"There is nothing to undo in this chat.")
	failChatUndoConflict = failure.New(failure.Conflict, "chat_undo_conflict",
		"This change cannot be undone, because its specs have changed since.")
	failChatUndoStashed = failure.New(failure.Conflict, "chat_undo_edits_stashed",
		"The change is undone. Your uncommitted edits conflicted with it and are in the git stash.")
	failChatNotUndone = failure.New(failure.Fault, "chat_not_undone",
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
	RevertedRound int           `json:"reverted_round"`
	ThreadID      string        `json:"thread_id"`
	Mode          core.ChatMode `json:"mode"` // always "task"
}

// UndoPlanningRound takes back the last change of a chat that still applies: the
// commit of its specs, or the prompt of its task (POST …/agent/undo).
// ?thread= names the chat, else it is the active one.
func (b *Board) UndoPlanningRound(w http.ResponseWriter, r *http.Request) {
	if b.chatsNotOpened(w, r) {
		return
	}
	s := b.Store
	threadID := b.threadIDFromRequest(r)
	if task, pinned := b.TaskOfChat(threadID); pinned {
		round, refused := undoPromptRound(r.Context(), s, threadID, task)
		if refused != nil {
			refuse(w, r, refused)
			return
		}
		reply.JSON(w, http.StatusOK, undoPromptResponse{RevertedRound: round, ThreadID: threadID, Mode: core.ModeTask})
		return
	}
	places := b.SpecPlaces()
	defer b.SharesSpecs(r.Context(), places)()
	undone, err := agentsession.UndoRound(r.Context(), places, threadID)
	stashed := errors.Is(err, gitcommit.ErrEditsStashed)
	if err == nil || stashed {
		b.CancelTasksOfRound(r.Context(), s, undone.Tasks)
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

// undoPromptRound takes back the last change that a chat made to the prompt of its task, and
// returns which round of the chat that was.
func undoPromptRound(ctx context.Context, s *store.Store, threadID string, task uuid.UUID) (int, *core.Refusal) {
	round, err := undoTaskPrompt(ctx, s, task, threadID)
	if errors.Is(err, agentsession.ErrNothingToUndo) {
		return 0, &core.Refusal{Failure: failChatNothingToUndo}
	}
	if err != nil {
		if refused := core.PromptRefusal(ctx, s, task.String()); refused != nil {
			return 0, refused
		}
		return 0, &core.Refusal{Failure: failChatNotUndone, Cause: err}
	}
	return round, nil
}
