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
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failChatTaskGone = newFailure(http.StatusConflict, "chat_task_gone",
		"The task of this chat no longer exists. Start a new chat.")
	failChatTaskStarted = newFailure(http.StatusConflict, "chat_task_started",
		"The prompt of this task can no longer be changed, because the task has already started. "+
			"Create a new task to use another prompt.")
	failChatPromptNotSaved = newFailure(http.StatusInternalServerError, "chat_prompt_not_saved",
		"The new prompt could not be saved, and the task keeps the old one. Send your message again.")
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

// changeTaskPrompt gives a task a new prompt and records the round, so that the
// chat can undo it. It returns the number of the round, counted over all chats
// about the task.
func changeTaskPrompt(ctx context.Context, s *store.Store, id uuid.UUID, threadID, prompt string) (int, error) {
	rounds, err := promptRounds(ctx, s, id)
	if err != nil {
		return 0, err
	}
	previous, resumeHint, err := s.UpdateTaskPromptDirect(ctx, id, prompt)
	if err != nil {
		return 0, err
	}
	round := len(rounds) + 1
	event := store.NewPromptRoundEvent(threadID, round, previous, prompt, resumeHint)
	if err := s.InsertEvent(ctx, id, store.EventTypePromptRound, event); err != nil {
		slog.Warn("chat: record a round of the task's prompt; it cannot be undone", "task", id, "err", err)
	}
	return round, nil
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
