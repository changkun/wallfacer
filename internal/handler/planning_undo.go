// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"slices"

	"github.com/google/uuid"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/pkg/gitcommit"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
)

// undoResult is the JSON payload returned by UndoPlanningRound.
type undoResult struct {
	Round         int      `json:"round"`
	Summary       string   `json:"summary"`
	FilesReverted []string `json:"files_reverted"`
	Workspace     string   `json:"workspace"`
}

// UndoPlanningRound creates a forward `git revert` commit that undoes the
// caller's most recent planning round (commit carrying a matching
// Plan-Thread trailer). Using `git revert` rather than `git reset --hard
// HEAD~1` lets undo succeed even when another thread has committed
// afterwards — each thread's rounds are independently revertible in
// their own time.
//
// The revert commit itself carries `Plan-Thread: <id>` and
// `Plan-Round: N+1` trailers so it's attributable to the same thread and
// keeps round numbering monotonic.
//
// The `?thread=<id>` query parameter selects the caller's thread; when
// omitted, the active thread is used. Dispatched board tasks referenced
// by the reverted commit are cancelled (same behavior as the pre-revert
// design). Dirty user edits are stashed across the revert.
//
// Responds 409 if the thread has no planning commits to undo, or if the
// revert produces a merge conflict. In the conflict case the revert is
// aborted so the working tree is left clean.
func (h *Handler) UndoPlanningRound(w http.ResponseWriter, r *http.Request) {
	if !h.requireVisibleWorkspace(w, r) {
		return
	}
	ctx := r.Context()
	threadID := h.threadIDFromRequest(r)

	// Task-mode threads use event rewind rather than git revert.
	if cs := h.lookupThreadStore(threadID); cs != nil {
		if sess, err := cs.LoadSession(); err == nil && sess.FocusedTask != "" {
			if taskUUID, err := uuid.Parse(sess.FocusedTask); err == nil {
				h.undoTaskModeRound(ctx, w, threadID, taskUUID)
				return
			}
		}
	}

	undone, err := agentsession.UndoRound(ctx, h.currentWorkspaces(), threadID)
	stashed := errors.Is(err, gitcommit.ErrEditsStashed)
	switch {
	case errors.Is(err, agentsession.ErrNothingToUndo):
		httpjson.Write(w, http.StatusConflict, map[string]any{
			"error": "no planning commits to undo for this thread",
		})
		return
	case errors.Is(err, gitcommit.ErrConflict):
		httpjson.Write(w, http.StatusConflict, map[string]any{
			"error":     "revert conflict; working tree left unchanged",
			"detail":    err.Error(),
			"workspace": undone.Workspace,
		})
		return
	case err != nil && !stashed:
		http.Error(w, "git commit (revert): "+err.Error(), http.StatusInternalServerError)
		return
	}

	// The revert is in history, so the tasks the round dispatched are cancelled
	// even when the user's edits could not be put back.
	for _, id := range undone.Tasks {
		if s, ok := h.currentStore(); ok {
			if err := h.cancelLinkedTask(ctx, s, id.String()); err != nil {
				slog.Warn("undo: cancel the task of a reverted dispatch", "task", id, "err", err)
			}
		}
	}
	if stashed {
		httpjson.Write(w, http.StatusConflict, map[string]any{
			"error":     "stash pop conflict after undo; stash retained for manual resolution",
			"detail":    err.Error(),
			"workspace": undone.Workspace,
		})
		return
	}
	httpjson.Write(w, http.StatusOK, undoResult{
		Round:         undone.Round,
		Summary:       undone.Summary,
		FilesReverted: undone.Files,
		Workspace:     undone.Workspace,
	})
}

// undoTaskModeRound rewinds the most recent prompt_round event on taskUUID
// that was written by threadID and has not yet been superseded by a
// prompt_round_revert. The task's Prompt is restored to the previous value
// atomically and a prompt_round_revert event is appended. No git operations
// are performed. Returns 409 when no unreverted rounds exist for this thread.
//
// Response shape: {reverted_round, thread_id, mode: "task"}.
// This differs from the spec-mode undoResult; the UI branches on mode.
func (h *Handler) undoTaskModeRound(ctx context.Context, w http.ResponseWriter, threadID string, taskUUID uuid.UUID) {
	s, ok := h.currentStore()
	if !ok {
		http.Error(w, "store not configured", http.StatusServiceUnavailable)
		return
	}

	events, err := s.GetEvents(ctx, taskUUID)
	if err != nil {
		http.Error(w, "failed to read task events", http.StatusInternalServerError)
		return
	}

	// Collect round numbers already reverted by this thread.
	revertedRounds := map[int]bool{}
	for _, ev := range events {
		if ev.EventType != store.EventTypePromptRoundRevert {
			continue
		}
		var data store.PromptRoundRevertData
		if err := json.Unmarshal(ev.Data, &data, jsonopt.Read); err != nil {
			continue
		}
		if data.ThreadID == threadID {
			revertedRounds[data.RevertedRound] = true
		}
	}

	// Walk events newest-first; pick the first prompt_round for this thread
	// whose round is not yet reverted. Within a thread, event order equals
	// round order, so the first match is the highest un-reverted round.
	var target *store.PromptRoundData
	for _, ev := range slices.Backward(events) {
		if ev.EventType != store.EventTypePromptRound {
			continue
		}
		var data store.PromptRoundData
		if err := json.Unmarshal(ev.Data, &data, jsonopt.Read); err != nil {
			continue
		}
		if data.ThreadID != threadID || revertedRounds[data.Round] {
			continue
		}
		cp := data
		target = &cp
		break
	}

	if target == nil {
		httpjson.Write(w, http.StatusConflict, map[string]any{
			"error": "no planning rounds to undo for this thread",
		})
		return
	}

	if _, _, err := s.UpdateTaskPromptDirect(ctx, taskUUID, target.PrevPrompt); err != nil {
		http.Error(w, "failed to restore task prompt: "+err.Error(), http.StatusUnprocessableEntity)
		return
	}

	_ = s.InsertEvent(ctx, taskUUID, store.EventTypePromptRoundRevert,
		store.NewPromptRoundRevertEvent(threadID, target.Round))

	httpjson.Write(w, http.StatusOK, map[string]any{
		"reverted_round": target.Round,
		"thread_id":      threadID,
		"mode":           "task",
	})
}
