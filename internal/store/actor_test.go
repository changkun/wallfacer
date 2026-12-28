// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store_test

import (
	"context"
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

// TestInsertEvent_StampsActorFromContext covers the main contract:
// a ctx decorated with WithActorPrincipal produces an event whose
// ActorSub and ActorType match.
func TestInsertEvent_StampsActorFromContext(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	s, err := storetest.NewFileStore(t, dir)
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	t.Cleanup(s.WaitCompaction)

	task, err := s.CreateTaskWithOptions(context.Background(), store.TaskCreateOptions{
		Prompt: "p",
	})
	if err != nil {
		t.Fatalf("CreateTaskWithOptions: %v", err)
	}

	ctx := store.WithActorPrincipal(context.Background(), "user-abc", store.ActorUser)
	if err := s.InsertEvent(ctx, task.ID, store.EventTypeSystem, map[string]string{"msg": "hi"}); err != nil {
		t.Fatalf("InsertEvent: %v", err)
	}

	events, err := s.GetEvents(context.Background(), task.ID)
	if err != nil {
		t.Fatalf("GetEvents: %v", err)
	}
	// Last event is the one we just inserted; earlier ones come from
	// CreateTaskWithOptions's own state transitions.
	last := events[len(events)-1]
	if last.ActorSub != "user-abc" {
		t.Errorf("ActorSub = %q, want user-abc", last.ActorSub)
	}
	if last.ActorType != "user" {
		t.Errorf("ActorType = %q, want user", last.ActorType)
	}
}

// TestInsertEvent_NoActorCtx covers anonymous writes: an
// unannotated ctx produces empty attribution, indistinguishable on
// disk from pre-Phase-2 records.
func TestInsertEvent_NoActorCtx(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	s, err := storetest.NewFileStore(t, dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.WaitCompaction)

	task, err := s.CreateTaskWithOptions(context.Background(), store.TaskCreateOptions{Prompt: "p"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.InsertEvent(context.Background(), task.ID, store.EventTypeSystem, map[string]string{"msg": "anon"}); err != nil {
		t.Fatal(err)
	}
	events, _ := s.GetEvents(context.Background(), task.ID)
	last := events[len(events)-1]
	if last.ActorSub != "" || last.ActorType != "" {
		t.Errorf("expected empty attribution, got (%q,%q)", last.ActorSub, last.ActorType)
	}
}
