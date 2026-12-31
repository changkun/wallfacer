// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"errors"
	"time"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/comments"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/logger"
)

// isTaskLockedByAgent reports whether any task-mode agent session currently
// has an in-flight turn pinned to taskID. Returns (true, threadID) when locked.
func (b *Board) isTaskLockedByAgent(taskID string) (bool, string) {
	return b.Chats.IsTaskLocked(taskID)
}

// cascadeArchiveThreadsForTask archives all non-archived task-mode threads
// pinned to taskID and sets their AutoArchivedByTaskLifecycle flag.
func (b *Board) cascadeArchiveThreadsForTask(taskID string) {
	tm := b.Chats.Sessions()
	if tm == nil {
		return
	}
	archived, err := tm.CascadeArchiveForTask(taskID)
	if err != nil {
		logger.Core.Warn("cascade archive threads failed", "task", taskID, "err", err)
		return
	}
	if len(archived) > 0 {
		logger.Core.Debug("cascade archived task-mode threads", "task", taskID, "threads", archived)
	}
}

// cascadeUnarchiveThreadsForTask reverses AutoArchivedByTaskLifecycle archiving
// for threads pinned to taskID (only those still carrying the cascade flag).
func (b *Board) cascadeUnarchiveThreadsForTask(taskID string) {
	tm := b.Chats.Sessions()
	if tm == nil {
		return
	}
	if err := tm.CascadeUnarchiveForTask(taskID); err != nil {
		logger.Core.Warn("cascade unarchive threads failed", "task", taskID, "err", err)
	}
}

// LookupThreadStore resolves a thread ID to its ConversationStore.
// Returns nil if the thread manager is not configured or the ID is
// empty / unknown (the latter so callers can return an empty response
// for "no thread yet" rather than a 404).
func (b *Board) LookupThreadStore(id string) *agentsession.ConversationStore {
	tm := b.Chats.Sessions()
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
	failChatNotArchived = failure.New(failure.Conflict, "chat_not_archived",
		"Archive this chat before deleting it.")
	failChatArchived = failure.New(failure.Conflict, "chat_archived",
		"This chat is archived. Unarchive it first.")
	failChatNameMissing = failure.New(failure.Invalid, "chat_name_missing",
		"Enter a name for the chat.")
	failChatMessageGone = failure.New(failure.Conflict, "chat_message_gone",
		"This message was already sent or deleted.")
)

// ChatRefusal tells the person why something was not done to a chat.
func ChatRefusal(err error) *Refusal {
	for _, known := range []struct {
		err     error
		failure failure.Failure
	}{
		{agentsession.ErrThreadNotFound, FailChatNotFound},
		{agentsession.ErrThreadNotArchived, failChatNotArchived},
		{agentsession.ErrThreadArchived, failChatArchived},
		{agentsession.ErrThreadNameMissing, failChatNameMissing},
		{agentsession.ErrNotWaiting, failChatMessageGone},
	} {
		if errors.Is(err, known.err) {
			return &Refusal{Failure: known.failure}
		}
	}
	return &Refusal{Failure: FailChatNotSaved, Cause: err}
}

// ChatMode is what a chat is about.
//
//ts:export ChatMode
type ChatMode string

// What a chat is about.
const (
	modeSpec ChatMode = "spec"
	ModeTask ChatMode = "task"
)

// ThreadSummary is a chat in the list of chats.
//
//ts:export ChatSession
type ThreadSummary struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Created  time.Time `json:"created"`
	Updated  time.Time `json:"updated"`
	Archived bool      `json:"archived"`
	Active   bool      `json:"active,omitzero"` // the one opened last
	Unread   bool      `json:"unread,omitzero"` // the last answer has not been on a screen
	Mode     ChatMode  `json:"mode"`
	TaskID   string    `json:"task_id,omitempty"` // with mode "task"
	Project  string    `json:"project,omitempty"` // that of the task, when it is about one

	Waiting []WaitingMessage `json:"waiting,omitempty"` // the first sent first
}

// WaitingMessage is one that was sent while the agent answered another.
//
//ts:export WaitingChatMessage
type WaitingMessage struct {
	ID          string            `json:"id"`
	Text        string            `json:"text"`
	Model       string            `json:"model,omitempty"` // the chosen one
	FocusedSpec string            `json:"focused_spec,omitempty"`
	Files       []attachment.File `json:"files,omitempty"`
	Comments    []comments.Asked  `json:"comments,omitempty"`
	Sent        time.Time         `json:"sent"`
	Refused     string            `json:"refused,omitempty"` // why it holds back its chat
}

// SummarizeThread returns a chat as the list of chats shows it.
func (b *Board) SummarizeThread(ctx context.Context, m agentsession.SessionMeta) ThreadSummary {
	chats := b.Chats.Sessions()
	mode, taskID := threadMode(chats, m.ID)
	var waiting []WaitingMessage
	for _, o := range chats.Waiting(m.ID) {
		waiting = append(waiting, WaitingMessage{
			ID: o.ID, Text: o.Text, Model: o.Model, FocusedSpec: o.FocusedSpec, Files: o.Files, Comments: o.Comments, Sent: o.Sent, Refused: o.Refused,
		})
	}
	return ThreadSummary{
		ID:       m.ID,
		Name:     m.Name,
		Created:  m.Created.UTC(),
		Updated:  m.Updated.UTC(),
		Archived: m.Archived,
		Active:   m.ID == chats.ActiveID(),
		Unread:   m.Unread,
		Mode:     mode,
		TaskID:   taskID,
		Project:  b.projectOfChat(ctx, m.ID),
		Waiting:  waiting,
	}
}

// threadMode returns what a chat is about, with the task when it is one. A chat
// that cannot be read counts as one about specs.
func threadMode(chats *agentsession.Manager, id string) (mode ChatMode, taskID string) {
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
	return ModeTask, session.FocusedTask
}
