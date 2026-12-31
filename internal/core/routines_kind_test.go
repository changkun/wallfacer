// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"testing"

	"latere.ai/x/wallfacer/internal/store"
)

// TestTryAutoPromote_SkipsRoutineCards verifies that a routine card in
// backlog is never promoted to in_progress. Routine cards are schedule
// templates; the scheduler engine — not the autoimplement — fires them.
func TestTryAutoPromote_SkipsRoutineCards(t *testing.T) {
	t.Parallel()
	b := newTestBoard(t)
	b.SetAutoimplement(true)
	ctx := context.Background()

	routine, err := b.Store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
		Prompt:                 "daily triage",
		Kind:                   store.TaskKindRoutine,
		RoutineIntervalSeconds: 3600,
		RoutineEnabled:         true,
	})
	if err != nil {
		t.Fatalf("CreateTask (routine): %v", err)
	}

	b.tryAutoPromote(ctx)

	got, err := b.Store.GetTask(ctx, routine.ID)
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	if got.Status != store.TaskStatusBacklog {
		t.Fatalf("routine card status = %q, want backlog", got.Status)
	}
}
