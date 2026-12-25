// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/pkg/gitcommit"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failChatNothingToUndo = newFailure(http.StatusConflict, "chat_nothing_to_undo",
		"There is nothing left to undo in this chat.")
	failChatUndoConflict = newFailure(http.StatusConflict, "chat_undo_conflict",
		"This change cannot be undone, because its specs were changed again afterwards. Nothing was changed.")
	failChatUndoStashed = newFailure(http.StatusConflict, "chat_undo_edits_stashed",
		"The change is undone, but your uncommitted edits to its specs did not fit. They are kept in the git stash.")
	failChatNotUndone = newFailure(http.StatusInternalServerError, "chat_not_undone",
		"The change could not be undone. The server log has the reason.")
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
// commit of its specs, or the prompt of its task (POST /api/agent/undo).
// ?thread= names the chat, else it is the active one.
func (h *Handler) UndoPlanningRound(w http.ResponseWriter, r *http.Request) {
	if !h.requireVisibleWorkspace(w, r) {
		return
	}
	s, ok := h.requireStore(w, r)
	if !ok {
		return
	}
	threadID := h.threadIDFromRequest(r)
	if h.chatHidden(r, threadID) {
		fail(w, r, failChatNotFound, nil)
		return
	}
	if task, pinned := h.taskOfChat(threadID); pinned {
		h.undoPromptRound(w, r, s, threadID, task)
		return
	}
	undone, err := agentsession.UndoRound(r.Context(), h.currentWorkspaces(), threadID)
	stashed := errors.Is(err, gitcommit.ErrEditsStashed)
	if err == nil || stashed {
		h.cancelTasksOfRound(r.Context(), s, undone.Tasks)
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
		httpjson.Write(w, http.StatusOK, undoResponse{
			Round:         undone.Round,
			Summary:       undone.Summary,
			FilesReverted: undone.Files,
			Workspace:     undone.Workspace,
		})
	}
}

// taskOfChat returns the task that a chat is about.
func (h *Handler) taskOfChat(threadID string) (uuid.UUID, bool) {
	mode, id := threadMode(h.threadsManager(), threadID)
	task, err := uuid.Parse(id)
	return task, mode == modeTask && err == nil
}

// cancelTasksOfRound cancels the tasks that an undone round had sent to the
// board. The round is in the history as undone, so one that fails is only logged.
func (h *Handler) cancelTasksOfRound(ctx context.Context, s *store.Store, tasks []uuid.UUID) {
	for _, id := range tasks {
		if err := h.cancelLinkedTask(ctx, s, id.String()); err != nil {
			slog.Warn("undo: cancel the task of an undone dispatch", "task", id, "err", err)
		}
	}
}

func (h *Handler) undoPromptRound(w http.ResponseWriter, r *http.Request, s *store.Store, threadID string, task uuid.UUID) {
	round, err := undoTaskPrompt(r.Context(), s, task, threadID)
	if errors.Is(err, agentsession.ErrNothingToUndo) {
		fail(w, r, failChatNothingToUndo, nil)
		return
	}
	if err != nil {
		if refused := promptRefusal(r.Context(), s, task.String()); refused != nil {
			refused.answer(w, r)
			return
		}
		fail(w, r, failChatNotUndone, err)
		return
	}
	httpjson.Write(w, http.StatusOK, undoPromptResponse{RevertedRound: round, ThreadID: threadID, Mode: modeTask})
}
