// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"testing"

	"github.com/google/uuid"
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

func TestRecordFetchFailure(t *testing.T) {
	s := newTestStore(t)
	task, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "fetch fail"})

	if err := s.RecordFetchFailure(bg(), task.ID, "connection refused"); err != nil {
		t.Fatalf("RecordFetchFailure: %v", err)
	}
	got, _ := s.GetTask(bg(), task.ID)
	if got.LastFetchError != "connection refused" {
		t.Errorf("LastFetchError = %q, want %q", got.LastFetchError, "connection refused")
	}
	if got.LastFetchErrorAt == nil {
		t.Error("LastFetchErrorAt should be set")
	}
}

func TestClearFetchFailure(t *testing.T) {
	s := newTestStore(t)
	task, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "fetch fail"})

	s.RecordFetchFailure(bg(), task.ID, "error") //nolint:errcheck

	if err := s.ClearFetchFailure(bg(), task.ID); err != nil {
		t.Fatalf("ClearFetchFailure: %v", err)
	}
	got, _ := s.GetTask(bg(), task.ID)
	if got.LastFetchError != "" {
		t.Errorf("LastFetchError = %q, want empty", got.LastFetchError)
	}
	if got.LastFetchErrorAt != nil {
		t.Error("LastFetchErrorAt should be nil after clear")
	}
}

func TestClearFetchFailure_UnknownID(t *testing.T) {
	s := newTestStore(t)
	// Unknown ID with no task in s.tasks → early return (no error, no write).
	if err := s.ClearFetchFailure(bg(), uuid.New()); err != nil {
		t.Fatalf("ClearFetchFailure for unknown ID should silently return nil, got: %v", err)
	}
}
