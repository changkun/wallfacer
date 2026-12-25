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
		Prompt: "old", Criteria: "old", Timeout: 5, MountWorktrees: true, CustomFailPatterns: []string{"kept"},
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
		Limits:   store.TaskLimits{Timeout: new(9999), MaxCostUSD: new(1.5), MaxInputTokens: new(100)},
	})
	want := *created
	want.Prompt, want.Criteria, want.ModelOverride, want.Sandbox = "new", "", new("opus"), harness.Codex
	want.SandboxByActivity, want.CustomPassPatterns = routes, []string{"ok"}
	want.FreshStart, want.MountWorktrees, want.ScheduledAt = true, false, &at
	want.Timeout, want.MaxCostUSD, want.MaxInputTokens = 1440, 1.5, 100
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
	if err := s.EditTask(ctx, uuid.New(), store.TaskEdit{}); err == nil || errors.Is(err, store.ErrEditTask) {
		t.Errorf("a task that does not exist: %v, want an error of its own", err)
	}
}
