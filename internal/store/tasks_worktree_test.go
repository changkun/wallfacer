// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"testing"
)

// TestUpdateTaskCommitMessage_Overwrite verifies that a second call replaces
// the previously stored commit message.
func TestUpdateTaskCommitMessage_Overwrite(t *testing.T) {
	s := newTestStore(t)

	task, err := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "overwrite test", Kind: TaskKindTask})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	first := "initial commit message"
	second := "updated commit message"

	if err := s.UpdateTaskCommitMessage(bg(), task.ID, first); err != nil {
		t.Fatalf("UpdateTaskCommitMessage (first): %v", err)
	}
	if err := s.UpdateTaskCommitMessage(bg(), task.ID, second); err != nil {
		t.Fatalf("UpdateTaskCommitMessage (second): %v", err)
	}

	got, err := s.GetTask(bg(), task.ID)
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	if got.CommitMessage != second {
		t.Errorf("expected %q, got %q", second, got.CommitMessage)
	}
}
