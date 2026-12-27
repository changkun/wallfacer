// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestTakeText(t *testing.T) {
	s := newTestStore(t)
	ctx := t.Context()
	shared := Shared{Board: "b", ID: "1", Version: 1, Needs: []string{"2"}}
	made, err := s.CreateTaskWithOptions(ctx, TaskCreateOptions{Prompt: "One", Shared: &shared})
	if err != nil {
		t.Fatal(err)
	}
	shared.Needs[0] = "changed by the caller"
	if err := s.ForceUpdateTaskStatus(ctx, made.ID, TaskStatusWaiting); err != nil {
		t.Fatal(err)
	}
	if err := s.TakeText(ctx, made.ID, SharedText{Title: "Two", Prompt: "Do two", Criteria: "It is two", Tags: []string{"x"}, DependsOn: []string{"3"}}, Shared{Board: "b", ID: "1", Version: 2, ChangedBy: "bob"}); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetTask(ctx, made.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Two" || got.Prompt != "Do two" || got.Criteria != "It is two" || !slices.Equal(got.Tags, []string{"x"}) || !slices.Equal(got.DependsOn, []string{"3"}) || got.Shared.Version != 2 {
		t.Errorf("the task is %+v", got)
	}
	if !got.IsOn("b") || got.IsOn("c") || got.HasLeft() || made.Shared.Needs[0] != "2" {
		t.Errorf("it is on %+v, and was on %+v", got.Shared, made.Shared)
	}
	if err := s.TextSeen(ctx, made.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetTask(ctx, made.ID); got.Shared.ChangedBy != "" || !got.UpdatedAt.Equal(mustTask(t, s, made.ID).UpdatedAt) {
		t.Errorf("a text that was seen is %+v", got.Shared)
	}

	left := Shared{Board: "b", ID: "1", Left: true}
	if err := s.SetShared(ctx, made.ID, &left); err != nil {
		t.Fatal(err)
	}
	if got := mustTask(t, s, made.ID); got.IsOn("b") || !got.HasLeft() {
		t.Errorf("it is on %+v", got.Shared)
	}
	if err := s.SetShared(ctx, made.ID, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.TextSeen(ctx, made.ID); err != nil {
		t.Fatal(err)
	}
	if got := mustTask(t, s, made.ID); got.Shared != nil || got.HasLeft() {
		t.Errorf("it is on %+v", got.Shared)
	}
}

func mustTask(t *testing.T, s *Store, id uuid.UUID) *Task {
	t.Helper()
	got, err := s.GetTask(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// What somebody said elsewhere keeps the time at which they said it.
func TestAddRemark_KeepsItsTime(t *testing.T) {
	s := newTestStore(t)
	made, err := s.CreateTaskWithOptions(t.Context(), TaskCreateOptions{Prompt: "One"})
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(-time.Hour)
	for _, sent := range []time.Time{at, {}} {
		if err := s.AddRemark(t.Context(), made.ID, Remark{ID: uuid.New(), Person: "bob", Text: "Hello", Sent: sent}); err != nil {
			t.Fatal(err)
		}
	}
	if said := mustTask(t, s, made.ID).Remarks; !said[0].Sent.Equal(at) || time.Since(said[1].Sent) > time.Minute || !said[0].Unread {
		t.Errorf("it has %+v", said)
	}
}
