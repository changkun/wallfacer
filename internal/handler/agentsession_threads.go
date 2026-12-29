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

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/comments"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/reply"
)

// isTaskLockedByAgent reports whether any task-mode agent session currently
// has an in-flight turn pinned to taskID. Returns (true, threadID) when locked.
func (b *Board) isTaskLockedByAgent(taskID string) (bool, string) {
	return b.agentSession.IsTaskLocked(taskID)
}

// cascadeArchiveThreadsForTask archives all non-archived task-mode threads
// pinned to taskID and sets their AutoArchivedByTaskLifecycle flag.
func (b *Board) cascadeArchiveThreadsForTask(taskID string) {
	tm := b.agentSession.Sessions()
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
func (b *Board) cascadeUnarchiveThreadsForTask(taskID string) {
	tm := b.agentSession.Sessions()
	if tm == nil {
		return
	}
	if err := tm.CascadeUnarchiveForTask(taskID); err != nil {
		logger.Handler.Warn("cascade unarchive threads failed", "task", taskID, "err", err)
	}
}

// threadIDFromRequest returns the thread ID from the `?thread=` query
// parameter, or the active thread's ID when none is supplied. Returns
// an empty string if no thread is active or the chats could not be opened.
func (b *Board) threadIDFromRequest(r *http.Request) string {
	if q := strings.TrimSpace(r.URL.Query().Get("thread")); q != "" {
		return q
	}
	tm := b.agentSession.Sessions()
	if tm == nil {
		return ""
	}
	return tm.ActiveID()
}

// chatHidden reports whether a chat is about a task that the caller may not see.
// To the caller it is a chat that does not exist.
func (b *Board) chatHidden(r *http.Request, id string) bool {
	return b.chatHiddenFrom(r.Context(), id)
}

func (b *Board) chatHiddenFrom(ctx context.Context, id string) bool {
	p := principalFrom(ctx)
	if p == nil {
		return false
	}
	taskID, pinned := b.taskOfChat(id)
	if !pinned {
		return false
	}
	// The chat of a task that is gone stays with everyone, as before.
	task, exists := b.store.FindTask(ctx, nil, taskID)
	return exists && !p.Sees(&task.Task)
}

// runningChat returns the chat that ?thread= names, or without it the one the
// agent answers in. It is false when the caller may not see that chat.
func (b *Board) runningChat(r *http.Request) (string, bool) {
	id := cmp.Or(strings.TrimSpace(r.URL.Query().Get("thread")), b.agentSession.BusyThreadID())
	return id, !b.chatHidden(r, id)
}

// lookupThreadStore resolves a thread ID to its ConversationStore.
// Returns nil if the thread manager is not configured or the ID is
// empty / unknown (the latter so callers can return an empty response
// for "no thread yet" rather than a 404).
func (b *Board) lookupThreadStore(id string) *agentsession.ConversationStore {
	tm := b.agentSession.Sessions()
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
	failChatMessageGone = newFailure(http.StatusConflict, "chat_message_gone",
		"The agent has this message already, or it was taken back.")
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
		{agentsession.ErrNotWaiting, failChatMessageGone},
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
	Project  string    `json:"project,omitempty"` // that of the task, when it is about one

	Waiting []waitingMessage `json:"waiting,omitempty"` // the first sent first
}

// waitingMessage is one that was sent while the agent answered another.
//
//ts:export WaitingChatMessage
type waitingMessage struct {
	ID          string            `json:"id"`
	Text        string            `json:"text"`
	Model       string            `json:"model,omitempty"` // the chosen one
	FocusedSpec string            `json:"focused_spec,omitempty"`
	Files       []attachment.File `json:"files,omitempty"`
	Comments    []comments.Asked  `json:"comments,omitempty"`
	Sent        time.Time         `json:"sent"`
	Refused     string            `json:"refused,omitempty"` // why it holds back its chat
}

//ts:export ChatSessionList
type threadList struct {
	Threads      []threadSummary `json:"threads"`
	ActiveID     string          `json:"active_id"`
	BusyThreadID string          `json:"busy_thread_id"` // the one the agent answers in
}

func (b *Board) summarizeThread(ctx context.Context, m agentsession.SessionMeta) threadSummary {
	chats := b.agentSession.Sessions()
	mode, taskID := threadMode(chats, m.ID)
	var waiting []waitingMessage
	for _, o := range chats.Waiting(m.ID) {
		waiting = append(waiting, waitingMessage{
			ID: o.ID, Text: o.Text, Model: o.Model, FocusedSpec: o.FocusedSpec, Files: o.Files, Comments: o.Comments, Sent: o.Sent, Refused: o.Refused,
		})
	}
	return threadSummary{
		ID:       m.ID,
		Name:     m.Name,
		Created:  m.Created.UTC(),
		Updated:  m.Updated.UTC(),
		Archived: m.Archived,
		Active:   m.ID == chats.ActiveID(),
		Mode:     mode,
		TaskID:   taskID,
		Project:  b.projectOfChat(ctx, m.ID),
		Waiting:  waiting,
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

// ListAgentSessions lists the chats of the workspace, with
// ?includeArchived=true also the archived ones.
func (b *Board) ListAgentSessions(w http.ResponseWriter, r *http.Request) {
	list := threadList{Threads: []threadSummary{}}
	if b.chatsNotOpened(w, r) {
		return
	}
	chats := b.agentSession.Sessions()
	for _, m := range chats.List(r.URL.Query().Get("includeArchived") == "true") {
		if b.chatHidden(r, m.ID) {
			continue
		}
		list.Threads = append(list.Threads, b.summarizeThread(r.Context(), m))
	}
	if active := chats.ActiveID(); !b.chatHidden(r, active) {
		list.ActiveID = active
	}
	if busy := b.agentSession.BusyThreadID(); !b.chatHidden(r, busy) {
		list.BusyThreadID = busy
	}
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
	task, refused := b.findChatTask(r.Context(), req.FocusedTask)
	if refused != nil {
		refused.answer(w, r)
		return
	}
	if refused := b.checkProject(req.Project); refused != nil {
		refused.answer(w, r)
		return
	}
	meta, err := chats.Create(strings.TrimSpace(req.Name), req.Project, agentsession.ResumeInfo{FocusedTask: task})
	if err != nil {
		fail(w, r, failChatNotSaved, err)
		return
	}
	reply.JSON(w, http.StatusCreated, b.summarizeThread(r.Context(), meta))
}

type patchThreadRequest struct {
	Name  *string `json:"name"`
	State string  `json:"state,omitzero"`
}

// PatchAgentSession changes one thing about a chat and returns it: its name, or
// its state, which is "archived", "visible" or "active". A chat that the agent
// answers in cannot be archived.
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
	if b.chatHidden(r, id) {
		fail(w, r, failChatNotFound, nil)
		return
	}
	var err error
	switch {
	case req.Name != nil:
		err = chats.Rename(id, *req.Name)
	case req.State == "archived" && b.agentSession.BusyThreadID() == id:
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
	b.answerNext() // what waits in an archived chat goes on when it is back
	reply.JSON(w, http.StatusOK, b.summarizeThread(r.Context(), meta))
}

// DeleteAgentSession removes an archived chat and its messages for good.
func (b *Board) DeleteAgentSession(w http.ResponseWriter, r *http.Request) {
	chats, ok := b.requireChats(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if b.chatHidden(r, id) {
		fail(w, r, failChatNotFound, nil)
		return
	}
	if b.agentSession.BusyThreadID() == id {
		fail(w, r, failChatBusy, nil)
		return
	}
	if err := chats.Delete(id); err != nil {
		chatRefusal(err).answer(w, r)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
