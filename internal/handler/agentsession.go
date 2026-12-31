// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"net/http"
	"slices"
	"time"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/reply"
)

// What can be in the way of a chat.
var (
	failChatBusy = failure.New(failure.Conflict, "chat_busy",
		"The agent is still replying. Wait for it or stop it, then try again.")
	failChatNotRunning = failure.New(failure.Conflict, "chat_not_running",
		"The agent is not replying in this chat.")
	failChatTime = failure.New(failure.Invalid, "chat_time_invalid",
		"The messages could not be loaded. Reload the page.")
)

// requireChats returns the chats of the workspace. It answers the request when it
// returns false.
func (b *Board) requireChats(w http.ResponseWriter, r *http.Request) (*agentsession.Manager, bool) {
	if len(b.Folders()) == 0 {
		fail(w, r, core.FailNoWorkspace, nil)
		return nil, false
	}
	if b.chatsNotOpened(w, r) {
		return nil, false
	}
	return b.Chats.Sessions(), true
}

// chatsNotOpened answers the request when the chats of the workspace could not be
// opened, and reports whether it did.
func (b *Board) chatsNotOpened(w http.ResponseWriter, r *http.Request) bool {
	err := b.Chats.SessionsError()
	if err == nil {
		return false
	}
	fail(w, r, core.FailChatsNotOpened, err)
	return true
}

//ts:export ChatAcknowledgement
type chatOutcomeResponse struct {
	Status core.ChatOutcome `json:"status"`
}

// GetAgentMessages returns the messages of a chat, oldest first, or none for a
// chat that does not exist yet. ?thread= names the chat, else it is the active
// one. ?before= leaves out what is not older than a time in RFC 3339.
//
// ?from= is for a client that has the messages up to the one of this time: they begin with that
// one, or the first of several, which shows the client that it has the beginning of the same
// chat. Without such a message they are all, as in a chat that was emptied. A message can be older
// than the one before it, because one that waits has the time at which it was sent.
func (b *Board) GetAgentMessages(w http.ResponseWriter, r *http.Request) {
	if b.chatsNotOpened(w, r) {
		return
	}
	before, err := timeIn(r, "before")
	from, fromErr := timeIn(r, "from")
	if err := cmp.Or(err, fromErr); err != nil {
		fail(w, r, failChatTime, err)
		return
	}
	id := b.threadIDFromRequest(r)
	chat := b.LookupThreadStore(id)
	if chat == nil {
		reply.JSON(w, http.StatusOK, []agentsession.Message{})
		return
	}
	stored, err := chat.Messages()
	if err != nil {
		fail(w, r, core.FailChatUnreadable, err)
		return
	}
	if i := slices.IndexFunc(stored, func(m agentsession.Message) bool { return m.Timestamp.Equal(from) }); i > 0 {
		stored = stored[i:]
	}
	if !before.IsZero() {
		stored = slices.DeleteFunc(stored, func(m agentsession.Message) bool { return !m.Timestamp.Before(before) })
	}
	if err := b.ShowChanges(r.Context(), id, chat, stored); err != nil {
		fail(w, r, core.FailChatUnreadable, err)
		return
	}
	reply.JSON(w, http.StatusOK, append([]agentsession.Message{}, stored...))
}

// timeIn reads a time in RFC 3339 from the query, which is zero when there is none.
func timeIn(r *http.Request, name string) (time.Time, error) {
	text := r.URL.Query().Get(name)
	if text == "" {
		return time.Time{}, nil
	}
	return time.Parse(time.RFC3339Nano, text)
}

// StreamAgentMessages streams what the agent does, one event a line like the
// steps of a task. The answer is 204 when no reply is being written in the chat that
// ?thread= names, or in any chat without it.
func (b *Board) StreamAgentMessages(w http.ResponseWriter, r *http.Request) {
	// The output exists from the moment that the message is accepted.
	output := b.Chats.LogReader(b.runningChat(r))
	if output == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	flusher, ok := openTextStream(w, r)
	if !ok {
		return
	}
	w.WriteHeader(http.StatusOK)
	flusher.Flush()
	relayLiveChunks(r.Context(), w, flusher, output)
}

// ClearAgentMessages removes the messages of a chat, those that wait too, and
// what the agent remembers of it. ?thread= names the chat, else it is the active one.
func (b *Board) ClearAgentMessages(w http.ResponseWriter, r *http.Request) {
	if b.chatsNotOpened(w, r) {
		return
	}
	id := b.threadIDFromRequest(r)
	if b.LookupThreadStore(id) != nil {
		if err := b.Chats.Sessions().Clear(id); err != nil {
			fail(w, r, core.FailChatNotSaved, err)
			return
		}
	}
	reply.JSON(w, http.StatusOK, chatOutcomeResponse{Status: core.ChatCleared})
}

// InterruptAgentMessage stops the reply that is being written, in the chat that
// ?thread= names or in any chat without it.
func (b *Board) InterruptAgentMessage(w http.ResponseWriter, r *http.Request) {
	if !b.Chats.Interrupt(b.runningChat(r)) {
		fail(w, r, failChatNotRunning, nil)
		return
	}
	reply.JSON(w, http.StatusOK, chatOutcomeResponse{Status: core.ChatInterrupted})
}
