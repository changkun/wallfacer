// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"testing"

	"latere.ai/x/wallfacer/internal/agentsession"
)

func TestIsTaskLocked_TrueDuringTurn(t *testing.T) {
	t.Parallel()
	b := newTestBoard(t)
	tm := b.Chats.Sessions()
	chat, err := tm.Create("", "", agentsession.ResumeInfo{})
	if err != nil {
		t.Fatal(err)
	}
	threadID := chat.ID

	// Pin the thread to a synthetic task ID.
	const taskID = "00000000-0000-0000-0000-000000000001"
	cs, err := tm.Store(threadID)
	if err != nil {
		t.Fatalf("tm.Store: %v", err)
	}
	if err := cs.SaveSession(agentsession.ResumeInfo{FocusedTask: taskID}); err != nil {
		t.Fatalf("SaveSession: %v", err)
	}

	// Not busy yet — should return false.
	if locked, _ := b.isTaskLockedByAgent(taskID); locked {
		t.Error("isTaskLockedByAgent: want false when not busy")
	}

	// Mark the agent session busy on this thread.
	turn, begun := b.Chats.Begin(threadID)
	if !begun {
		t.Fatal("the session is busy")
	}

	locked, gotThreadID := b.isTaskLockedByAgent(taskID)
	if !locked {
		t.Error("isTaskLockedByAgent: want true while exec in flight")
	}
	if gotThreadID != threadID {
		t.Errorf("thread_id = %q, want %q", gotThreadID, threadID)
	}

	// A different task ID should not be locked.
	if locked2, _ := b.isTaskLockedByAgent("other-task-id"); locked2 {
		t.Error("isTaskLockedByAgent: want false for unrelated task")
	}

	// Clear busy — should return false again.
	turn.End()
	if locked3, _ := b.isTaskLockedByAgent(taskID); locked3 {
		t.Error("isTaskLockedByAgent: want false after exec ends")
	}
}
