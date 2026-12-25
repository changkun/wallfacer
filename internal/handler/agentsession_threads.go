// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/logger"
)

// isTaskLockedByAgent reports whether any task-mode agent session currently
// has an in-flight turn pinned to taskID. Returns (true, threadID) when locked.
func (h *Handler) isTaskLockedByAgent(taskID string) (bool, string) {
	if h.agentSession == nil {
		return false, ""
	}
	return h.agentSession.IsTaskLocked(taskID)
}

// cascadeArchiveThreadsForTask archives all non-archived task-mode threads
// pinned to taskID and sets their AutoArchivedByTaskLifecycle flag.
func (h *Handler) cascadeArchiveThreadsForTask(taskID string) {
	tm := h.threadsManager()
	if tm == nil {
		return
	}
	archived, err := tm.CascadeArchiveForTask(taskID)
	if err != nil {
		logger.Handler.Warn("cascade archive threads failed", "task", taskID, "err", err)
		return
	}
	if len(archived) > 0 {
		logger.Handler.Debug("cascade archived task-mode threads", "task", taskID, "threads", archived)
	}
}

// cascadeUnarchiveThreadsForTask reverses AutoArchivedByTaskLifecycle archiving
// for threads pinned to taskID (only those still carrying the cascade flag).
func (h *Handler) cascadeUnarchiveThreadsForTask(taskID string) {
	tm := h.threadsManager()
	if tm == nil {
		return
	}
	if err := tm.CascadeUnarchiveForTask(taskID); err != nil {
		logger.Handler.Warn("cascade unarchive threads failed", "task", taskID, "err", err)
	}
}

// threadsManager returns the runtime's session manager if both are
// configured, else nil.
func (h *Handler) threadsManager() *agentsession.Manager {
	if h.agentSession == nil {
		return nil
	}
	return h.agentSession.Sessions()
}

// threadIDFromRequest returns the thread ID from the `?thread=` query
// parameter, or the active thread's ID when none is supplied. Returns
// an empty string if no thread manager is configured or no thread is
// active.
func (h *Handler) threadIDFromRequest(r *http.Request) string {
	if q := strings.TrimSpace(r.URL.Query().Get("thread")); q != "" {
		return q
	}
	tm := h.threadsManager()
	if tm == nil {
		return ""
	}
	return tm.ActiveID()
}

// chatHidden reports whether a chat is about a task that the caller may not see.
// To the caller it is a chat that does not exist.
func (h *Handler) chatHidden(r *http.Request, id string) bool {
	return h.chatHiddenFrom(r.Context(), id)
}

func (h *Handler) chatHiddenFrom(ctx context.Context, id string) bool {
	p := principalFrom(ctx)
	if p == nil {
		return false
	}
	taskID, pinned := h.taskOfChat(id)
	if !pinned {
		return false
	}
	// The chat of a task that is gone stays with everyone, as before.
	task, exists := h.currentStore().FindTask(ctx, nil, taskID)
	return exists && !p.Sees(&task.Task)
}

// runningChat returns the chat that ?thread= names, or without it the one the
// agent answers in. It is false when the caller may not see that chat.
func (h *Handler) runningChat(r *http.Request) (string, bool) {
	id := cmp.Or(strings.TrimSpace(r.URL.Query().Get("thread")), h.agentSession.BusyThreadID())
	return id, !h.chatHidden(r, id)
}

// lookupThreadStore resolves a thread ID to its ConversationStore.
// Returns nil if the thread manager is not configured or the ID is
// empty / unknown (the latter so callers can return an empty response
// for "no thread yet" rather than a 404).
func (h *Handler) lookupThreadStore(id string) *agentsession.ConversationStore {
	tm := h.threadsManager()
	if tm == nil || id == "" {
		return nil
	}
	s, err := tm.Store(id)
	if err != nil {
		return nil
	}
	return s
}

var (
	failChatNotArchived = newFailure(http.StatusConflict, "chat_not_archived",
		"Archive this chat before you delete it.")
	failChatArchived = newFailure(http.StatusConflict, "chat_archived",
		"This chat is archived. Take it out of the archive first.")
	failChatNameMissing = newFailure(http.StatusBadRequest, "chat_name_missing",
		"A chat needs a name. Write one and try again.")
	failChatChangeMissing = newFailure(http.StatusBadRequest, "chat_change_missing",
		"The request names no change to the chat. Give it a name or one of the states archived, visible and active.")
)

// chatRefusal tells the person why something was not done to a chat.
func chatRefusal(err error) *refusal {
	for _, known := range []struct {
		err     error
		failure failure
	}{
		{agentsession.ErrThreadNotFound, failChatNotFound},
		{agentsession.ErrThreadNotArchived, failChatNotArchived},
		{agentsession.ErrThreadArchived, failChatArchived},
		{agentsession.ErrThreadNameMissing, failChatNameMissing},
	} {
		if errors.Is(err, known.err) {
			return &refusal{failure: known.failure}
		}
	}
	return &refusal{failure: failChatNotSaved, cause: err}
}

// chatMode is what a chat is about.
//
//ts:export ChatMode
type chatMode string

const (
	modeSpec chatMode = "spec"
	modeTask chatMode = "task"
)

//ts:export ChatSession
type threadSummary struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Created  time.Time `json:"created"`
	Updated  time.Time `json:"updated"`
	Archived bool      `json:"archived"`
	Active   bool      `json:"active,omitzero"` // the one opened last
	Mode     chatMode  `json:"mode"`
	TaskID   string    `json:"task_id,omitempty"` // with mode "task"
}

//ts:export ChatSessionList
type threadList struct {
	Threads      []threadSummary `json:"threads"`
	ActiveID     string          `json:"active_id"`
	BusyThreadID string          `json:"busy_thread_id"` // the one the agent answers in
}

func summarizeThread(chats *agentsession.Manager, m agentsession.SessionMeta) threadSummary {
	mode, taskID := threadMode(chats, m.ID)
	return threadSummary{
		ID:       m.ID,
		Name:     m.Name,
		Created:  m.Created.UTC(),
		Updated:  m.Updated.UTC(),
		Archived: m.Archived,
		Active:   m.ID == chats.ActiveID(),
		Mode:     mode,
		TaskID:   taskID,
	}
}

// threadMode returns what a chat is about, with the task when it is one. A chat
// that cannot be read counts as one about specs.
func threadMode(chats *agentsession.Manager, id string) (mode chatMode, taskID string) {
	if chats == nil {
		return modeSpec, ""
	}
	chat, err := chats.Store(id)
	if err != nil {
		return modeSpec, ""
	}
	session, err := chat.LoadSession()
	if err != nil || session.FocusedTask == "" {
		return modeSpec, ""
	}
	return modeTask, session.FocusedTask
}

// ListAgentSessions lists the chats of the open workspace, with
// ?includeArchived=true also the archived ones.
func (h *Handler) ListAgentSessions(w http.ResponseWriter, r *http.Request) {
	list := threadList{Threads: []threadSummary{}}
	// A hidden workspace looks like one without chats, as in /api/config.
	if h.workspaceHiddenFromRequest(r) {
		httpjson.Write(w, http.StatusOK, list)
		return
	}
	if h.chatsNotOpened(w, r) {
		return
	}
	chats := h.threadsManager()
	if chats == nil {
		httpjson.Write(w, http.StatusOK, list)
		return
	}
	for _, m := range chats.List(r.URL.Query().Get("includeArchived") == "true") {
		if h.chatHidden(r, m.ID) {
			continue
		}
		list.Threads = append(list.Threads, summarizeThread(chats, m))
	}
	if active := chats.ActiveID(); !h.chatHidden(r, active) {
		list.ActiveID = active
	}
	if busy := h.agentSession.BusyThreadID(); !h.chatHidden(r, busy) {
		list.BusyThreadID = busy
	}
	httpjson.Write(w, http.StatusOK, list)
}

type createThreadRequest struct {
	Name        string `json:"name"`         // else "Chat N"
	FocusedTask string `json:"focused_task"` // makes it a chat about this task
}

// CreateAgentSession creates a chat. The body is optional.
func (h *Handler) CreateAgentSession(w http.ResponseWriter, r *http.Request) {
	chats, ok := h.requireChats(w, r)
	if !ok {
		return
	}
	req, ok := decodeOptionalBody[createThreadRequest](w, r)
	if !ok {
		return
	}
	task, refused := h.findChatTask(r.Context(), req.FocusedTask)
	if refused != nil {
		refused.answer(w, r)
		return
	}
	meta, err := chats.Create(strings.TrimSpace(req.Name), agentsession.ResumeInfo{FocusedTask: task})
	if err != nil {
		fail(w, r, failChatNotSaved, err)
		return
	}
	httpjson.Write(w, http.StatusCreated, summarizeThread(chats, meta))
}

type patchThreadRequest struct {
	Name  *string `json:"name"`
	State string  `json:"state"`
}

// PatchAgentSession changes one thing about a chat and returns it: its name, or
// its state, which is "archived", "visible" or "active". A chat that the agent
// answers in cannot be archived.
func (h *Handler) PatchAgentSession(w http.ResponseWriter, r *http.Request) {
	chats, ok := h.requireChats(w, r)
	if !ok {
		return
	}
	req, ok := decodeBody[patchThreadRequest](w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if h.chatHidden(r, id) {
		fail(w, r, failChatNotFound, nil)
		return
	}
	var err error
	switch {
	case req.Name != nil:
		err = chats.Rename(id, *req.Name)
	case req.State == "archived" && h.agentSession.BusyThreadID() == id:
		fail(w, r, failChatBusy, nil)
		return
	case req.State == "archived":
		err = chats.Archive(id)
	case req.State == "visible":
		err = chats.Unarchive(id)
	case req.State == "active":
		err = chats.SetActiveID(id)
	default:
		fail(w, r, failChatChangeMissing, nil)
		return
	}
	var meta agentsession.SessionMeta
	if err == nil {
		meta, err = chats.Meta(id)
	}
	if err != nil {
		chatRefusal(err).answer(w, r)
		return
	}
	httpjson.Write(w, http.StatusOK, summarizeThread(chats, meta))
}

// DeleteAgentSession removes an archived chat and its messages for good.
func (h *Handler) DeleteAgentSession(w http.ResponseWriter, r *http.Request) {
	chats, ok := h.requireChats(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if h.chatHidden(r, id) {
		fail(w, r, failChatNotFound, nil)
		return
	}
	if h.agentSession.BusyThreadID() == id {
		fail(w, r, failChatBusy, nil)
		return
	}
	if err := chats.Delete(id); err != nil {
		chatRefusal(err).answer(w, r)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
