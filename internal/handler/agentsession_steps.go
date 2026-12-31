// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"latere.ai/x/wallfacer/internal/agentsession"
)

// A chatStep is what Wallfacer does itself for a command, before an agent is asked. It
// returns what the chat says of it, and then no agent is asked. With nothing to say, the
// agent answers.
type chatStep func(b *Board, ctx context.Context, t *agentTurn, words string) *agentsession.Message

var chatSteps = map[string]chatStep{
	"dispatch": (*Board).dispatchInChat,
	"status":   (*Board).changeStatusInChat,
	"validate": (*Board).checkFormInChat,
	"wrapup":   (*Board).beginFinish,
	"condense": (*Board).findArchived,
}

// takeStep carries out the command of a message. It reports false when an agent has to
// answer.
func (b *Board) takeStep(ctx context.Context, t *agentTurn) bool {
	command, words, _ := b.commandRegistry.In(t.message)
	step := chatSteps[command.Name]
	if step == nil {
		return false
	}
	note := step(b, ctx, t, words)
	if note == nil {
		return false
	}
	t.append(*note)
	t.keepStep(note.Content)
	t.threads.Replied(t.threadID)
	return true
}

// keepStep has the next message of the chat tell the agent of this command. A harness knows
// only what it was asked itself.
func (t agentTurn) keepStep(came string) {
	info, err := t.conversation.LoadSession()
	if err == nil {
		info.Steps += fmt.Sprintf("- %s: %s\n", t.message, strings.ReplaceAll(came, "\n", " "))
		err = t.conversation.SaveSession(info)
	}
	if err != nil {
		slog.Warn("chat: the agent will not be told of a command", "thread", t.threadID, "err", err)
	}
}

func tellOfSteps(steps string) string {
	if steps == "" {
		return ""
	}
	return "Since your last answer the person has given these commands, and Wallfacer has carried them out:\n" + strings.TrimSpace(steps)
}

// say is a note as the result of a step.
func (t agentTurn) say(text string) *agentsession.Message {
	note := t.note(text)
	return &note
}

// refuse says why a step was not taken. A fault of the server is logged, because the chat
// does not tell of its cause.
func (t agentTurn) refuse(why *refusal) *agentsession.Message {
	if why.failure.Status() >= http.StatusInternalServerError {
		slog.Error("chat: a command was not carried out", "thread", t.threadID, "command", t.message, "code", why.failure.Code(), "err", why.cause)
	}
	return t.say(naming(why.failure.Message(), why.missing()))
}
