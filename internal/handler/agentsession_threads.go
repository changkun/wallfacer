// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"net/http"
	"strings"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/reply"
)

// threadIDFromRequest returns the thread ID from the `?thread=` query
// parameter, or the active thread's ID when none is supplied. Returns
// an empty string if no thread is active or the chats could not be opened.
func (b *Board) threadIDFromRequest(r *http.Request) string {
	if q := strings.TrimSpace(r.URL.Query().Get("thread")); q != "" {
		return q
	}
	tm := b.Chats.Sessions()
	if tm == nil {
		return ""
	}
	return tm.ActiveID()
}

// runningChat returns the chat that ?thread= names, or without it the one the
// agent answers in.
func (b *Board) runningChat(r *http.Request) string {
	return cmp.Or(strings.TrimSpace(r.URL.Query().Get("thread")), b.Chats.BusyThreadID())
}

var failChatChangeMissing = failure.New(failure.Invalid, "chat_change_missing",
	"The request contains no change. Send a name, or one of the states archived, visible, active and read.")

//ts:export ChatSessionList
type threadList struct {
	Threads      []core.ThreadSummary `json:"threads"`
	ActiveID     string               `json:"active_id"`
	BusyThreadID string               `json:"busy_thread_id"` // the one the agent answers in
}

// ListAgentSessions lists the chats of the workspace, with
// ?includeArchived=true also the archived ones.
func (b *Board) ListAgentSessions(w http.ResponseWriter, r *http.Request) {
	list := threadList{Threads: []core.ThreadSummary{}}
	if b.chatsNotOpened(w, r) {
		return
	}
	chats := b.Chats.Sessions()
	for _, m := range chats.List(r.URL.Query().Get("includeArchived") == "true") {
		list.Threads = append(list.Threads, b.SummarizeThread(r.Context(), m))
	}
	list.ActiveID, list.BusyThreadID = chats.ActiveID(), b.Chats.BusyThreadID()
	reply.JSON(w, http.StatusOK, list)
}

type createThreadRequest struct {
	Project     string `json:"project,omitzero"`
	Name        string `json:"name,omitzero"`         // else "Chat N"
	FocusedTask string `json:"focused_task,omitzero"` // makes it a chat about this task
}

// CreateAgentSession creates a chat. The body is optional.
func (b *Board) CreateAgentSession(w http.ResponseWriter, r *http.Request) {
	chats, ok := b.requireChats(w, r)
	if !ok {
		return
	}
	req, ok := decodeOptionalBody[createThreadRequest](w, r)
	if !ok {
		return
	}
	task, refused := b.FindChatTask(r.Context(), req.FocusedTask)
	if refused != nil {
		refuse(w, r, refused)
		return
	}
	if refused := b.CheckProject(req.Project); refused != nil {
		refuse(w, r, refused)
		return
	}
	meta, err := chats.Create(strings.TrimSpace(req.Name), req.Project, agentsession.ResumeInfo{FocusedTask: task})
	if err != nil {
		fail(w, r, core.FailChatNotSaved, err)
		return
	}
	reply.JSON(w, http.StatusCreated, b.SummarizeThread(r.Context(), meta))
}

type patchThreadRequest struct {
	Name  *string `json:"name"`
	State string  `json:"state,omitzero"`
}

// PatchAgentSession changes one thing about a chat and returns it: its name, or
// its state, which is "archived", "visible", "active", or "read" when its last answer is on a
// screen. A chat that the agent answers in cannot be archived.
func (b *Board) PatchAgentSession(w http.ResponseWriter, r *http.Request) {
	chats, ok := b.requireChats(w, r)
	if !ok {
		return
	}
	req, ok := decodeBody[patchThreadRequest](w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	var err error
	switch {
	case req.Name != nil:
		err = chats.Rename(id, *req.Name)
	case req.State == "archived" && b.Chats.BusyThreadID() == id:
		fail(w, r, failChatBusy, nil)
		return
	case req.State == "archived":
		err = chats.Archive(id)
	case req.State == "visible":
		err = chats.Unarchive(id)
	case req.State == "active":
		err = chats.SetActiveID(id)
	case req.State == "read":
		err = chats.Read(id)
	default:
		fail(w, r, failChatChangeMissing, nil)
		return
	}
	var meta agentsession.SessionMeta
	if err == nil {
		meta, err = chats.Meta(id)
	}
	if err != nil {
		refuse(w, r, core.ChatRefusal(err))
		return
	}
	b.AnswerNextMessage() // what waits in an archived chat goes on when it is back
	reply.JSON(w, http.StatusOK, b.SummarizeThread(r.Context(), meta))
}

// DeleteAgentSession removes an archived chat and its messages for good.
func (b *Board) DeleteAgentSession(w http.ResponseWriter, r *http.Request) {
	chats, ok := b.requireChats(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if b.Chats.BusyThreadID() == id {
		fail(w, r, failChatBusy, nil)
		return
	}
	if err := chats.Delete(id); err != nil {
		refuse(w, r, core.ChatRefusal(err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
