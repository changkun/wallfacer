// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

func TestEditTask(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, err := storetest.NewFileStore(t, dir)
	if err != nil {
		t.Fatal(err)
	}
	created, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
		Prompt: "old", Criteria: "old", MountWorktrees: true, CustomFailPatterns: []string{"kept"},
	})
	if err != nil {
		t.Fatal(err)
	}
	id := created.ID
	edit := func(e store.TaskEdit) *store.Task {
		t.Helper()
		if err := s.EditTask(ctx, id, e); err != nil {
			t.Fatal(err)
		}
		reopened, err := storetest.NewFileStore(t, dir)
		if err != nil {
			t.Fatal(err)
		}
		task, err := reopened.GetTask(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return task
	}

	at := time.Now().Add(time.Hour).Truncate(time.Second)
	routes := map[store.SandboxActivity]harness.ID{store.SandboxActivityTesting: harness.Codex}
	got := edit(store.TaskEdit{
		Prompt: new("new"), Criteria: new(""), Model: new(" opus "), Sandbox: new(harness.ID(" codex ")),
		SandboxByActivity: &routes, CustomPassPatterns: []string{"ok"}, FreshStart: new(true), MountWorktrees: new(false),
		Schedule: &store.Schedule{At: &at},
		Budget:   &store.Budget{Minutes: 9999, CostUSD: 1.5, Tokens: 100},
	})
	want := *created
	want.Prompt, want.Criteria, want.ModelOverride, want.Sandbox = "new", "", new("opus"), harness.Codex
	want.SandboxByActivity, want.CustomPassPatterns = routes, []string{"ok"}
	want.FreshStart, want.MountWorktrees, want.ScheduledAt = true, false, &at
	want.Budget = store.Budget{Minutes: 9999, CostUSD: 1.5, Tokens: 100}
	want.UpdatedAt, want.CreatedAt = got.UpdatedAt, got.CreatedAt
	if !got.ScheduledAt.Equal(at) {
		t.Errorf("starts at %v, want %v", got.ScheduledAt, at)
	}
	want.ScheduledAt = got.ScheduledAt
	if !reflect.DeepEqual(got, &want) {
		t.Errorf("task = %+v\nwant   %+v", got, &want)
	}

	got = edit(store.TaskEdit{Model: new(" "), CustomPassPatterns: []string{}, Schedule: &store.Schedule{}})
	if got.ModelOverride != nil || len(got.CustomPassPatterns) != 0 || got.ScheduledAt != nil || got.Prompt != "new" {
		t.Errorf("task = %+v, want no model, pattern or schedule and the rest as it was", got)
	}
	late := s.EditTask(ctx, id, store.TaskEdit{Was: store.TaskText{Prompt: new("old")}, Prompt: new("newer"), Model: new("opus")})
	if other, ok := errors.AsType[*store.TextChangedError](late); !ok || *other != (store.TextChangedError{Prompt: "new"}) {
		t.Errorf("a prompt written for another one: %v, want the one that is there", late)
	}
	if got = edit(store.TaskEdit{Was: store.TaskText{Prompt: new("new"), Criteria: new("")}, Criteria: new("it runs")}); got.Prompt != "new" || got.Criteria != "it runs" || got.ModelOverride != nil {
		t.Errorf("task = %+v, want the new criteria only", got)
	}
	if err := s.EditTask(ctx, uuid.New(), store.TaskEdit{}); err == nil || errors.Is(err, store.ErrEditTask) {
		t.Errorf("a task that does not exist: %v, want an error of its own", err)
	}
}
