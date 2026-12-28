// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"net/http"
	"slices"
	"time"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/agentsession"
)

var (
	failChatNotFound = newFailure(http.StatusNotFound, "chat_not_found",
		"This chat does not exist or was deleted.")
	failChatBusy = newFailure(http.StatusConflict, "chat_busy",
		"The agent is still working on a reply. Wait for it or stop it, then try again.")
	failAgentElsewhere = newFailure(http.StatusConflict, "chat_agent_elsewhere",
		"The agent is working for somebody else, so it was not stopped. Try again when it is done.")
	failChatNotRunning = newFailure(http.StatusConflict, "chat_not_running",
		"The agent is not writing a reply in this chat.")
	failChatUnreadable = newFailure(http.StatusInternalServerError, "chat_unreadable",
		"The messages of this chat could not be read. The server log has the reason.")
	failChatsNotOpened = newFailure(http.StatusInternalServerError, "chats_not_opened",
		"The chats of this workspace could not be opened. The server log has the reason.")
	failChatNotSaved = newFailure(http.StatusInternalServerError, "chat_not_saved",
		"The chat could not be saved. Check the free space on the disk, then try again.")
	failChatTime = newFailure(http.StatusBadRequest, "chat_time_invalid",
		"Messages cannot be looked up by this time. Reload the page and try again.")
)

// requireChats returns the chats of the workspace. It answers the request when it
// returns false.
func (b *Board) requireChats(w http.ResponseWriter, r *http.Request) (*agentsession.Manager, bool) {
	if len(b.Folders()) == 0 {
		fail(w, r, failNoWorkspace, nil)
		return nil, false
	}
	if b.chatsNotOpened(w, r) {
		return nil, false
	}
	return b.agentSession.Sessions(), true
}

// chatsNotOpened answers the request when the chats of the workspace could not be
// opened, and reports whether it did.
func (b *Board) chatsNotOpened(w http.ResponseWriter, r *http.Request) bool {
	err := b.agentSession.SessionsError()
	if err == nil {
		return false
	}
	fail(w, r, failChatsNotOpened, err)
	return true
}

//ts:export AgentSessionStatus
type sessionStatusResponse struct {
	Running bool `json:"running"`
}

//ts:export AgentSessionStopped
type sessionStoppedResponse struct {
	Stopped bool `json:"stopped"`
}

// chatOutcome is what a request did.
//
//ts:export ChatOutcome
type chatOutcome string

const (
	chatAccepted    chatOutcome = "accepted" // the agent answers it now
	chatWaits       chatOutcome = "waits"    // until the agent has answered others
	chatTakenBack   chatOutcome = "taken_back"
	chatCleared     chatOutcome = "cleared"
	chatInterrupted chatOutcome = "interrupted"
)

//ts:export ChatAcknowledgement
type chatOutcomeResponse struct {
	Status chatOutcome `json:"status"`
}

// GetAgentSessionStatus reports whether the agent session is running.
func (b *Board) GetAgentSessionStatus(w http.ResponseWriter, _ *http.Request) {
	httpjson.Write(w, http.StatusOK, sessionStatusResponse{Running: b.agentSession.IsRunning()})
}

// StartAgentSession starts the agent session, which the first message does as
// well. The answer is 202, or 200 when it was running already.
func (b *Board) StartAgentSession(w http.ResponseWriter, r *http.Request) {
	if len(b.Folders()) == 0 {
		fail(w, r, failNoWorkspace, nil)
		return
	}
	status := http.StatusAccepted
	if b.agentSession.IsRunning() {
		status = http.StatusOK
	}
	b.agentSession.Start()
	httpjson.Write(w, status, sessionStatusResponse{Running: true})
}

// StopAgentSession stops the agent session and the reply it is writing, unless
// the caller may not see the chat of that reply.
func (b *Board) StopAgentSession(w http.ResponseWriter, r *http.Request) {
	if b.chatHidden(r, b.agentSession.BusyThreadID()) {
		fail(w, r, failAgentElsewhere, nil)
		return
	}
	b.agentSession.Stop()
	httpjson.Write(w, http.StatusOK, sessionStoppedResponse{Stopped: true})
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
	chat := b.lookupThreadStore(id)
	if chat == nil || b.chatHidden(r, id) {
		httpjson.Write(w, http.StatusOK, []agentsession.Message{})
		return
	}
	stored, err := chat.Messages()
	if err != nil {
		fail(w, r, failChatUnreadable, err)
		return
	}
	if i := slices.IndexFunc(stored, func(m agentsession.Message) bool { return m.Timestamp.Equal(from) }); i > 0 {
		stored = stored[i:]
	}
	if !before.IsZero() {
		stored = slices.DeleteFunc(stored, func(m agentsession.Message) bool { return !m.Timestamp.Before(before) })
	}
	httpjson.Write(w, http.StatusOK, append([]agentsession.Message{}, stored...))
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
	id, ok := b.runningChat(r)
	if !ok {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	// The output exists from the moment that the message is accepted.
	output := b.agentSession.LogReader(id)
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
	if b.chatHidden(r, id) {
		fail(w, r, failChatNotFound, nil)
		return
	}
	if b.lookupThreadStore(id) != nil {
		if err := b.agentSession.Sessions().Clear(id); err != nil {
			fail(w, r, failChatNotSaved, err)
			return
		}
	}
	httpjson.Write(w, http.StatusOK, chatOutcomeResponse{Status: chatCleared})
}

// InterruptAgentMessage stops the reply that is being written, in the chat that
// ?thread= names or in any chat without it.
func (b *Board) InterruptAgentMessage(w http.ResponseWriter, r *http.Request) {
	if id, ok := b.runningChat(r); !ok || !b.agentSession.Interrupt(id) {
		fail(w, r, failChatNotRunning, nil)
		return
	}
	httpjson.Write(w, http.StatusOK, chatOutcomeResponse{Status: chatInterrupted})
}

// GetAgentCommands lists the slash commands.
func (h *Handler) GetAgentCommands(w http.ResponseWriter, _ *http.Request) {
	httpjson.Write(w, http.StatusOK, h.commandRegistry.Commands())
}
