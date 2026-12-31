// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import "latere.ai/x/wallfacer/internal/failure"

// What can be in the way of a chat.
var (
	FailChatNotFound = failure.New(failure.NotFound, "chat_not_found",
		"This chat does not exist or was deleted.")
	FailChatUnreadable = failure.New(failure.Fault, "chat_unreadable",
		"The messages of this chat could not be loaded. See the server log.")
	FailChatsNotOpened = failure.New(failure.Fault, "chats_not_opened",
		"The chats of this workspace could not be loaded. See the server log.")
	FailChatNotSaved = failure.New(failure.Fault, "chat_not_saved",
		"The chat could not be saved. Check the free disk space and try again.")
)

// ChatOutcome is what a request did.
//
//ts:export ChatOutcome
type ChatOutcome string

// What became of a message, or of the chat.
const (
	chatAccepted    ChatOutcome = "accepted" // the agent answers it now
	chatWaits       ChatOutcome = "waits"    // until the agent has answered others
	ChatTakenBack   ChatOutcome = "taken_back"
	ChatCleared     ChatOutcome = "cleared"
	ChatInterrupted ChatOutcome = "interrupted"
)
