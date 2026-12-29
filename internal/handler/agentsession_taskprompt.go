// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failChatTaskGone = newFailure(http.StatusConflict, "chat_task_gone",
		"The task of this chat no longer exists. Start a new chat to go on.")
	failChatTaskStarted = newFailure(http.StatusConflict, "chat_task_started",
		"The prompt of this task can no longer be changed, because the task has already started. "+
			"Create a new task to use another prompt.")
	failChatPromptNotSaved = newFailure(http.StatusInternalServerError, "chat_prompt_not_saved",
		"The task kept its old prompt, because the new one could not be saved. Send your message again.")
	failChatNotAboutTask = newFailure(http.StatusUnprocessableEntity, "chat_not_about_task",
		"This chat is not about the task, so it cannot change its prompt.")
)

// promptRefusal returns why the prompt of a task cannot be changed now, or nil
// when it can.
func promptRefusal(ctx context.Context, s *store.Store, taskID string) *refusal {
	id, err := uuid.Parse(taskID)
	if err != nil {
		return &refusal{failure: failChatTaskGone, cause: err}
	}
	task, err := s.GetTask(ctx, id)
	switch {
	case err != nil:
		return &refusal{failure: failChatTaskGone, cause: err}
	case task.Status != store.TaskStatusBacklog && task.Status != store.TaskStatusWaiting:
		return &refusal{failure: failChatTaskStarted, details: map[string]any{"task_status": task.Status}}
	}
	return nil
}

// aboutTask tells the agent of a chat how it helps with the prompt of a task, and what the task
// is. There is nothing to tell when the task cannot be read; the agent then gets the message of
// the person alone.
func aboutTask(ctx context.Context, templates *prompts.Manager, s *store.Store, taskID string) agentsession.Instructions {
	id, err := uuid.Parse(taskID)
	if err != nil {
		return nil
	}
	task, err := s.GetTask(ctx, id)
	if err != nil {
		return nil
	}
	now, prompt := time.Now().UTC(), promptOf(s, task)
	how := templates.TaskPromptRefine(prompts.RefinementData{
		CreatedAt: task.CreatedAt.UTC().Format(time.DateTime),
		Today:     now.Format(time.DateOnly),
		AgeDays:   int(math.Round(now.Sub(task.CreatedAt).Hours() / 24)),
		Status:    string(task.Status),
		Prompt:    prompt,
	})
	about := agentsession.Instructions{{About: "refine", Text: how + "\n\n" + agentsession.TaskPromptRules}}
	if strings.Contains(how, prompt) {
		return about // by a template of the person's own
	}
	return append(about, agentsession.Instruction{About: "task", Text: fmt.Sprintf(
		"The task was made on %s, and its state is %q. Its prompt now:\n\n<task>\n%s\n</task>", task.CreatedAt.UTC().Format(time.DateOnly), task.Status, prompt)})
}

// A promptChange is one round of work on the prompt of a task.
//
//ts:export TaskPromptChange
type promptChange struct {
	PrevPrompt string `json:"prev_prompt"`
	Round      int    `json:"round"` // counted over all chats about the task
}

// changeTaskPrompt gives a task a new prompt and records the round, so that the
// chat can undo it.
func changeTaskPrompt(ctx context.Context, s *store.Store, id uuid.UUID, threadID, prompt string) (promptChange, error) {
	rounds, err := promptRounds(ctx, s, id)
	if err != nil {
		return promptChange{}, err
	}
	previous, resumeHint, err := s.UpdateTaskPromptDirect(ctx, id, prompt)
	if err != nil {
		return promptChange{}, err
	}
	change := promptChange{PrevPrompt: previous, Round: len(rounds) + 1}
	event := store.NewPromptRoundEvent(threadID, change.Round, previous, prompt, resumeHint)
	if err := s.InsertEvent(ctx, id, store.EventTypePromptRound, event); err != nil {
		slog.Warn("chat: record a round of the task's prompt; it cannot be undone", "task", id, "err", err)
	}
	return change, nil
}

// promptRound is a recorded round. It is undone when its chat took it back.
type promptRound struct {
	store.PromptRoundData
	undone bool
}

// promptRounds returns the rounds of a task's prompt, oldest first.
func promptRounds(ctx context.Context, s *store.Store, id uuid.UUID) ([]promptRound, error) {
	events, err := s.GetEvents(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("read the events of the task: %w", err)
	}
	var rounds []promptRound
	for _, ev := range events {
		switch ev.EventType {
		case store.EventTypePromptRound:
			var round promptRound
			if err := json.Unmarshal(ev.Data, &round.PromptRoundData, jsonopt.Read); err != nil {
				return nil, fmt.Errorf("read a round of the prompt: %w", err)
			}
			rounds = append(rounds, round)
		case store.EventTypePromptRoundRevert:
			var revert store.PromptRoundRevertData
			if err := json.Unmarshal(ev.Data, &revert, jsonopt.Read); err != nil {
				return nil, fmt.Errorf("read an undone round of the prompt: %w", err)
			}
			for i := range rounds {
				if rounds[i].ThreadID == revert.ThreadID && rounds[i].Round == revert.RevertedRound {
					rounds[i].undone = true
				}
			}
		}
	}
	return rounds, nil
}

// undoTaskPrompt gives a task the prompt it had before the newest round of the
// chat that was not undone yet, and returns the number of that round.
func undoTaskPrompt(ctx context.Context, s *store.Store, id uuid.UUID, threadID string) (int, error) {
	rounds, err := promptRounds(ctx, s, id)
	if err != nil {
		return 0, err
	}
	for _, round := range slices.Backward(rounds) {
		if round.ThreadID != threadID || round.undone {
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

type updateTaskPromptRequest struct {
	TaskID   string `json:"task_id"`
	Prompt   string `json:"prompt"`
	ThreadID string `json:"thread_id"`
}

// UpdateTaskPromptTool changes the prompt of a task in the name of a chat about
// it, for scripts (POST …/agent/tool/update_task_prompt).
func (b *Board) UpdateTaskPromptTool(w http.ResponseWriter, r *http.Request) {
	chats, ok := b.requireChats(w, r)
	if !ok {
		return
	}
	req, ok := decodeBody[updateTaskPromptRequest](w, r)
	if !ok {
		return
	}
	s := b.store
	if _, refused := b.findChatTask(r.Context(), req.TaskID); refused != nil {
		refused.answer(w, r)
		return
	}
	threadID, prompt := strings.TrimSpace(req.ThreadID), strings.TrimSpace(req.Prompt)
	taskID, refused := b.findPinnedTask(chats, threadID, req.TaskID)
	switch {
	case refused == nil && prompt == "":
		refused = &refusal{failure: failTaskPromptMissing}
	case refused == nil:
		refused = promptRefusal(r.Context(), s, taskID.String())
	}
	if refused != nil {
		refused.answer(w, r)
		return
	}
	change, err := changeTaskPrompt(r.Context(), s, taskID, threadID, prompt)
	if err != nil {
		fail(w, r, failChatPromptNotSaved, err)
		return
	}
	reply.JSON(w, http.StatusOK, change)
}

// findPinnedTask returns the task when the chat is about it.
func (h *Handler) findPinnedTask(chats *agentsession.Manager, threadID, named string) (uuid.UUID, *refusal) {
	id, err := uuid.Parse(strings.TrimSpace(named))
	if err != nil {
		return uuid.Nil, &refusal{failure: failInvalidID, cause: err}
	}
	chat, err := chats.Store(threadID)
	if err != nil {
		return uuid.Nil, chatRefusal(err)
	}
	// Its task started, which archives the chats about it.
	if meta, err := chats.Meta(threadID); err == nil && meta.Archived && meta.AutoArchivedByTaskLifecycle {
		return uuid.Nil, &refusal{failure: failChatTaskStarted}
	}
	session, err := chat.LoadSession()
	if err != nil {
		return uuid.Nil, &refusal{failure: failChatUnreadable, cause: err}
	}
	if session.FocusedTask != id.String() {
		return uuid.Nil, &refusal{failure: failChatNotAboutTask, details: map[string]any{"task_id": session.FocusedTask}}
	}
	return id, nil
}
