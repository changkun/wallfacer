// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
)

// TestMutateTask_UpdatedAtPersistedAfterRefactoredMethod verifies that calling
// a refactored Update method exercises mutateTask: UpdatedAt is advanced and
// the change is visible both in-memory and after a fresh store reload from disk.
func TestMutateTask_UpdatedAtPersistedAfterRefactoredMethod(t *testing.T) {
	s := newTestStore(t)
	task, err := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "mutate test", Kind: TaskKindTask})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	before := task.UpdatedAt

	// Ensure the clock advances so UpdatedAt will be strictly after before.
	time.Sleep(2 * time.Millisecond)

	if err := s.UpdateTaskPosition(bg(), task.ID, 42); err != nil {
		t.Fatalf("UpdateTaskPosition: %v", err)
	}

	got, err := s.GetTask(bg(), task.ID)
	if err != nil || got == nil {
		t.Fatalf("GetTask: %v", err)
	}
	if !got.UpdatedAt.After(before) {
		t.Errorf("expected UpdatedAt to advance: got %v, want after %v", got.UpdatedAt, before)
	}
	if got.Position != 42 {
		t.Errorf("expected Position=42, got %d", got.Position)
	}

	// Verify persistence by loading through a fresh store backed by the same dir.
	s2, err := newTestFileStore(t, s.dir)
	if err != nil {
		t.Fatalf("NewStore (reload): %v", err)
	}
	loaded, err := s2.GetTask(bg(), task.ID)
	if err != nil || loaded == nil {
		t.Fatalf("GetTask from reloaded store: %v", err)
	}
	if loaded.Position != 42 {
		t.Errorf("persisted Position: got %d, want 42", loaded.Position)
	}
	if !loaded.UpdatedAt.Equal(got.UpdatedAt) {
		t.Errorf("persisted UpdatedAt mismatch: got %v, want %v", loaded.UpdatedAt, got.UpdatedAt)
	}
}

// TestMutateTask_AbortOnFnError verifies that when fn returns an error the task
// is not saved and UpdatedAt is not changed.
func TestMutateTask_AbortOnFnError(t *testing.T) {
	s := newTestStore(t)
	task, err := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "abort test", Kind: TaskKindTask})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	originalUpdatedAt := task.UpdatedAt

	time.Sleep(2 * time.Millisecond)

	// an edit with a nil pointer → fn does nothing → succeeds.
	// We need a fn that actually returns an error.  Use mutateTask directly.
	callErr := fmt.Errorf("intentional fn error")
	err = s.mutateTask(task.ID, func(_ *Task) error { return callErr })
	if !errors.Is(err, callErr) {
		t.Fatalf("expected callErr back, got %v", err)
	}

	// UpdatedAt must not have changed.
	got, err := s.GetTask(bg(), task.ID)
	if err != nil || got == nil {
		t.Fatalf("GetTask: %v", err)
	}
	if !got.UpdatedAt.Equal(originalUpdatedAt) {
		t.Errorf("UpdatedAt changed despite fn error: got %v, want %v", got.UpdatedAt, originalUpdatedAt)
	}
}

// TestUpdateTaskStatus_StartedAtSetOnFirstInProgress verifies that StartedAt is
// populated when a task transitions to in_progress for the first time.
func TestUpdateTaskStatus_StartedAtSetOnFirstInProgress(t *testing.T) {
	s := newTestStore(t)
	task, err := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "test task", Kind: TaskKindTask})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if task.StartedAt != nil {
		t.Fatal("expected StartedAt to be nil after creation")
	}

	before := time.Now()
	if err := s.UpdateTaskStatus(bg(), task.ID, TaskStatusInProgress); err != nil {
		t.Fatalf("UpdateTaskStatus: %v", err)
	}
	after := time.Now()

	got, err := s.GetTask(bg(), task.ID)
	if err != nil || got == nil {
		t.Fatalf("GetTask: %v", err)
	}
	if got.StartedAt == nil {
		t.Fatal("expected StartedAt to be set after in_progress transition")
	}
	if got.StartedAt.Before(before) || got.StartedAt.After(after) {
		t.Errorf("StartedAt %v not in [%v, %v]", got.StartedAt, before, after)
	}
}

// TestUpdateTaskStatus_StartedAtNotOverwrittenOnSecondInProgress verifies that
// StartedAt is preserved across multiple in_progress transitions (e.g. resume cycles).
func TestUpdateTaskStatus_StartedAtNotOverwrittenOnSecondInProgress(t *testing.T) {
	s := newTestStore(t)
	task, err := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "test task", Kind: TaskKindTask})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	// First transition: backlog → in_progress sets StartedAt.
	if err := s.UpdateTaskStatus(bg(), task.ID, TaskStatusInProgress); err != nil {
		t.Fatalf("first UpdateTaskStatus: %v", err)
	}
	first, err := s.GetTask(bg(), task.ID)
	if err != nil || first == nil || first.StartedAt == nil {
		t.Fatalf("expected StartedAt after first transition, err=%v", err)
	}
	originalStartedAt := *first.StartedAt

	// Move to waiting, then resume back to in_progress.
	if err := s.UpdateTaskStatus(bg(), task.ID, TaskStatusWaiting); err != nil {
		t.Fatalf("UpdateTaskStatus waiting: %v", err)
	}
	time.Sleep(5 * time.Millisecond) // ensure clock advances
	if err := s.UpdateTaskStatus(bg(), task.ID, TaskStatusInProgress); err != nil {
		t.Fatalf("second UpdateTaskStatus in_progress: %v", err)
	}

	second, err := s.GetTask(bg(), task.ID)
	if err != nil || second == nil {
		t.Fatalf("GetTask: %v", err)
	}
	if second.StartedAt == nil {
		t.Fatal("StartedAt should not be nil after second in_progress transition")
	}
	if !second.StartedAt.Equal(originalStartedAt) {
		t.Errorf("StartedAt changed: got %v, want %v", second.StartedAt, originalStartedAt)
	}
}

// TestForceUpdateTaskStatus_StartedAtSetOnInProgress verifies that
// ForceUpdateTaskStatus also captures StartedAt on first in_progress.
func TestForceUpdateTaskStatus_StartedAtSetOnInProgress(t *testing.T) {
	s := newTestStore(t)
	task, err := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "test task", Kind: TaskKindTask})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	if err := s.ForceUpdateTaskStatus(bg(), task.ID, TaskStatusInProgress); err != nil {
		t.Fatalf("ForceUpdateTaskStatus: %v", err)
	}

	got, err := s.GetTask(bg(), task.ID)
	if err != nil || got == nil {
		t.Fatalf("GetTask: %v", err)
	}
	if got.StartedAt == nil {
		t.Fatal("expected StartedAt to be set after ForceUpdateTaskStatus in_progress")
	}
}

// TestBuildAndSaveSummary_ExecutionDurationUsesStartedAt verifies that when
// StartedAt is set, ExecutionDurationSeconds reflects the active execution time
// (UpdatedAt - StartedAt) rather than wall-clock from creation.
func TestBuildAndSaveSummary_ExecutionDurationUsesStartedAt(t *testing.T) {
	s := newTestStore(t)
	task, err := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "timing test", Kind: TaskKindTask})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	// Simulate idle time in backlog before execution begins.
	time.Sleep(20 * time.Millisecond)

	// Transition to in_progress (captures StartedAt).
	if err := s.UpdateTaskStatus(bg(), task.ID, TaskStatusInProgress); err != nil {
		t.Fatalf("UpdateTaskStatus in_progress: %v", err)
	}

	// Simulate some execution time.
	time.Sleep(20 * time.Millisecond)

	// Force directly to done (writes summary); normal path goes via committing.
	if err := s.ForceUpdateTaskStatus(bg(), task.ID, TaskStatusDone); err != nil {
		t.Fatalf("ForceUpdateTaskStatus done: %v", err)
	}

	summary, err := s.LoadSummary(task.ID)
	if err != nil {
		t.Fatalf("LoadSummary: %v", err)
	}
	if summary == nil {
		t.Fatal("expected summary to exist after task done")
	}

	// ExecutionDurationSeconds should be shorter than DurationSeconds because
	// the task spent time in backlog before starting.
	if summary.ExecutionDurationSeconds >= summary.DurationSeconds {
		t.Errorf("expected ExecutionDurationSeconds (%v) < DurationSeconds (%v)",
			summary.ExecutionDurationSeconds, summary.DurationSeconds)
	}
	if summary.ExecutionDurationSeconds <= 0 {
		t.Errorf("expected ExecutionDurationSeconds > 0, got %v", summary.ExecutionDurationSeconds)
	}
}

// TestBuildAndSaveSummary_ExecutionDurationFallbackWithoutStartedAt verifies
// that old tasks without StartedAt fall back to DurationSeconds.
func TestBuildAndSaveSummary_ExecutionDurationFallbackWithoutStartedAt(t *testing.T) {
	s := newTestStore(t)
	task, err := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "no started_at task", Kind: TaskKindTask})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	// Force directly to done without going through in_progress (simulates old task).
	if err := s.ForceUpdateTaskStatus(bg(), task.ID, TaskStatusInProgress); err != nil {
		t.Fatalf("ForceUpdateTaskStatus in_progress: %v", err)
	}

	// Manually clear StartedAt to simulate old data without it.
	s.mu.Lock()
	t2, ok := s.tasks[task.ID]
	if ok {
		t2.StartedAt = nil
		s.saveTask(t2) //nolint:errcheck
	}
	s.mu.Unlock()

	if err := s.ForceUpdateTaskStatus(bg(), task.ID, TaskStatusDone); err != nil {
		t.Fatalf("ForceUpdateTaskStatus done: %v", err)
	}

	summary, err := s.LoadSummary(task.ID)
	if err != nil {
		t.Fatalf("LoadSummary: %v", err)
	}
	if summary == nil {
		t.Fatal("expected summary to exist")
	}

	// Without StartedAt, ExecutionDurationSeconds should equal DurationSeconds.
	if summary.ExecutionDurationSeconds != summary.DurationSeconds {
		t.Errorf("expected ExecutionDurationSeconds == DurationSeconds when StartedAt is nil, got %v vs %v",
			summary.ExecutionDurationSeconds, summary.DurationSeconds)
	}
}

// TestResetTaskForRetry_ClearsCurrentRefinement verifies that ResetTaskForRetry
// always clears CurrentRefinement regardless of the freshStart flag.
func TestResetTaskForRetry_ClearsCurrentRefinement(t *testing.T) {
	for _, freshStart := range []bool{true, false} {
		t.Run(fmt.Sprintf("freshStart=%v", freshStart), func(t *testing.T) {
			s := newTestStore(t)
			task, err := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "original prompt", Kind: TaskKindTask})
			if err != nil {
				t.Fatalf("CreateTask: %v", err)
			}

			// Older versions left such a job in the file.
			job := &RefinementJob{
				ID:     "job-1",
				Status: RefinementJobStatusRunning,
			}
			if err := s.mutateTask(task.ID, func(t *Task) error { t.CurrentRefinement = job; return nil }); err != nil {
				t.Fatal(err)
			}

			// Verify CurrentRefinement is set before reset.
			before, _ := s.GetTask(bg(), task.ID)
			if before.CurrentRefinement == nil {
				t.Fatal("expected CurrentRefinement to be set before reset")
			}

			if err := s.ResetTaskForRetry(bg(), task.ID, "new prompt", freshStart); err != nil {
				t.Fatalf("ResetTaskForRetry: %v", err)
			}

			got, _ := s.GetTask(bg(), task.ID)
			if got.CurrentRefinement != nil {
				t.Errorf("expected CurrentRefinement == nil after reset, got %+v", got.CurrentRefinement)
			}
		})
	}
}

// TestResetTaskForRetry_ClearsRefinementSessionsOnFreshStart verifies that
// RefineSessions is cleared when freshStart=true but preserved when freshStart=false.
func TestResetTaskForRetry_ClearsRefinementSessionsOnFreshStart(t *testing.T) {
	s := newTestStore(t)
	task, err := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "original prompt", Kind: TaskKindTask})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	// Older versions left such sessions in the file.
	refined := func(s *Store, id uuid.UUID) {
		t.Helper()
		if err := s.mutateTask(id, func(t *Task) error {
			t.RefineSessions = []RefinementSession{{ID: "session-1", StartPrompt: "original prompt", Result: "refined spec"}}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	refined(s, task.ID)

	before, _ := s.GetTask(bg(), task.ID)
	if len(before.RefineSessions) == 0 {
		t.Fatal("expected the RefineSessions of the file")
	}

	t.Run("freshStart=false preserves sessions", func(t *testing.T) {
		s2 := newTestStore(t)
		task2, _ := s2.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "original prompt", Kind: TaskKindTask})
		refined(s2, task2.ID)

		if err := s2.ResetTaskForRetry(bg(), task2.ID, "same prompt", false); err != nil {
			t.Fatalf("ResetTaskForRetry(freshStart=false): %v", err)
		}
		got, _ := s2.GetTask(bg(), task2.ID)
		if len(got.RefineSessions) == 0 {
			t.Error("expected RefineSessions to be preserved when freshStart=false")
		}
		if got.CurrentRefinement != nil {
			t.Error("expected CurrentRefinement to be nil regardless of freshStart")
		}
	})

	t.Run("freshStart=true clears sessions", func(t *testing.T) {
		if err := s.ResetTaskForRetry(bg(), task.ID, "new prompt", true); err != nil {
			t.Fatalf("ResetTaskForRetry(freshStart=true): %v", err)
		}
		got, _ := s.GetTask(bg(), task.ID)
		if len(got.RefineSessions) != 0 {
			t.Errorf("expected RefineSessions to be cleared when freshStart=true, got %d sessions", len(got.RefineSessions))
		}
		if got.CurrentRefinement != nil {
			t.Error("expected CurrentRefinement to be nil")
		}
	})
}

// TestResetTaskForRetry_RefreshesSearchIndex verifies that ResetTaskForRetry
// updates the in-memory search index to reflect the new prompt: the new prompt
// becomes findable and the old prompt no longer produces a false-positive hit.
// Before the fix, the index kept the old prompt because ResetTaskForRetry set
// t.Prompt without refreshing s.searchIndex[id].
func TestResetTaskForRetry_RefreshesSearchIndex(t *testing.T) {
	s := newTestStore(t)
	ctx := bg()

	task, err := s.CreateTaskWithOptions(ctx, TaskCreateOptions{Prompt: "oldprompt-needle", Kind: TaskKindTask})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	// Drive to failed so ResetTaskForRetry is a valid transition.
	if err := s.UpdateTaskStatus(ctx, task.ID, TaskStatusInProgress); err != nil {
		t.Fatalf("UpdateTaskStatus in_progress: %v", err)
	}
	if err := s.ForceUpdateTaskStatus(ctx, task.ID, TaskStatusFailed); err != nil {
		t.Fatalf("ForceUpdateTaskStatus failed: %v", err)
	}

	if err := s.ResetTaskForRetry(ctx, task.ID, "newprompt-needle", false); err != nil {
		t.Fatalf("ResetTaskForRetry: %v", err)
	}

	newHits, err := s.SearchTasks(ctx, nil, "newprompt-needle")
	if err != nil {
		t.Fatalf("SearchTasks(new): %v", err)
	}
	if len(newHits) != 1 {
		t.Fatalf("expected new prompt to be findable: got %d hits, want 1", len(newHits))
	}

	oldHits, err := s.SearchTasks(ctx, nil, "oldprompt-needle")
	if err != nil {
		t.Fatalf("SearchTasks(old): %v", err)
	}
	if len(oldHits) != 0 {
		t.Fatalf("expected old prompt to be unfindable: got %d hits, want 0", len(oldHits))
	}
}

func TestBuildAndSaveSummary_WithOversight(t *testing.T) {
	s := newTestStore(t)
	task, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "summary"})
	s.SaveOversight(task.ID, TaskOversight{Status: OversightStatusReady, Phases: []OversightPhase{{Title: "P1"}, {Title: "P2"}}}) //nolint:errcheck
	s.ForceUpdateTaskStatus(bg(), task.ID, TaskStatusInProgress)                                                                  //nolint:errcheck
	s.ForceUpdateTaskStatus(bg(), task.ID, TaskStatusDone)                                                                        //nolint:errcheck
	s.WaitCompaction()
	summary, _ := s.LoadSummary(task.ID)
	if summary == nil || summary.PhaseCount != 2 {
		t.Error("expected summary with PhaseCount=2")
	}
}
