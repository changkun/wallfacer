// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Tests for subscribe.go: Subscribe, Unsubscribe, and notify.
package store

import (
	"slices"
	"testing"
	"time"

	"latere.ai/x/pkg/pubsub"
)

func TestTitleGenerationDoesNotSurviveRestart(t *testing.T) {
	s := newTestStore(t)
	task, err := s.CreateTaskWithOptions(t.Context(), TaskCreateOptions{Prompt: "Name this task"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateTaskTitleGenerating(t.Context(), task.ID, true); err != nil {
		t.Fatal(err)
	}
	reopened, err := newTestFileStore(t, s.DataDir())
	if err != nil {
		t.Fatal(err)
	}
	got, err := reopened.GetTask(t.Context(), task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.TitleGenerating {
		t.Fatal("restarted task still claims a title agent is running")
	}
}

func TestSubscribe_DeleteSendsDeletedDelta(t *testing.T) {
	s := newTestStore(t)
	task, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "p"})

	ch, stop := s.Subscribe()
	defer stop()

	_ = s.DeleteTask(bg(), task.ID, "")

	select {
	case delta := <-ch:
		if delta.Value.Task == nil || delta.Value.Task.ID != task.ID {
			t.Errorf("expected delete delta for task %s, got %v", task.ID, delta.Value.Task)
		}
		if !delta.Value.Deleted {
			t.Error("expected Deleted=true for DeleteTask")
		}
	case <-time.After(time.Second):
		t.Error("expected notification after DeleteTask, timed out")
	}
}

func TestUnsubscribe_StopsNotifications(t *testing.T) {
	s := newTestStore(t)
	ch, stop := s.Subscribe()
	stop()

	_, _ = s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "p"})

	select {
	case <-ch:
		t.Error("should not receive notification after unsubscribe")
	case <-time.After(20 * time.Millisecond):
	}
}

func TestNotify_DeltaContainsCorrectTask(t *testing.T) {
	s := newTestStore(t)
	ch, stop := s.Subscribe()
	defer stop()

	task, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "hello"})

	select {
	case delta := <-ch:
		if delta.Value.Deleted {
			t.Error("expected Deleted=false")
		}
		if delta.Value.Task == nil {
			t.Fatal("expected non-nil Task")
		}
		if delta.Value.Task.ID != task.ID {
			t.Errorf("delta task ID mismatch: got %s want %s", delta.Value.Task.ID, task.ID)
		}
		if delta.Value.Task.Prompt != "hello" {
			t.Errorf("expected prompt 'hello', got %q", delta.Value.Task.Prompt)
		}
	case <-time.After(time.Second):
		t.Error("timed out waiting for delta")
	}
}

func TestSubscribe_DeltaPayloadIsIsolatedFromStore(t *testing.T) {
	s := newTestStore(t)
	task, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "hello"})

	s.mu.Lock()
	want := setTaskCloneFixture(t, s.tasks[task.ID])
	s.mu.Unlock()

	ch, stop := s.Subscribe()
	defer stop()

	s.mu.RLock()
	s.notify(s.tasks[task.ID], false)
	s.mu.RUnlock()

	var first pubsub.Sequenced[TaskDelta]
	select {
	case first = <-ch:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for first delta")
	}
	if first.Value.Task == nil {
		t.Fatal("expected task payload in first delta")
	}

	replayed, tooOld := s.DeltasSince(first.Seq - 1)
	if tooOld {
		t.Fatal("unexpected replay gap")
	}
	if len(replayed) != 1 {
		t.Fatalf("expected 1 replayed delta, got %d", len(replayed))
	}
	assertTaskMatchesSnapshot(t, replayed[0].Value.Task, want)

	// It is no part of the store, whatever becomes of it.
	mutateTaskCloneForIsolation(first.Value.Task)

	got, err := s.GetTask(bg(), task.ID)
	if err != nil {
		t.Fatalf("GetTask after delta mutation: %v", err)
	}
	assertTaskMatchesSnapshot(t, got, want)

	if err := s.UpdateTaskStatus(bg(), task.ID, TaskStatusInProgress); err != nil {
		t.Fatalf("UpdateTaskStatus: %v", err)
	}

	var second pubsub.Sequenced[TaskDelta]
	select {
	case second = <-ch:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for second delta")
	}
	if second.Value.Task == nil {
		t.Fatal("expected task payload in second delta")
	}
	if second.Value.Task.Status != TaskStatusInProgress {
		t.Fatalf("second delta status = %q, want %q", second.Value.Task.Status, TaskStatusInProgress)
	}
	if second.Value.Task.PromptHistory[0] != want.PromptHistory[0] {
		t.Fatalf("second delta prompt history = %q, want %q", second.Value.Task.PromptHistory[0], want.PromptHistory[0])
	}
	if second.Value.Task.WorktreePaths["/repo"] != want.WorktreePaths["/repo"] {
		t.Fatalf("second delta worktree path = %q, want %q", second.Value.Task.WorktreePaths["/repo"], want.WorktreePaths["/repo"])
	}
}

// Whoever is told looks at once, so the change is there before the signal.
func TestWatch_TellsAfterTheChange(t *testing.T) {
	s := newTestStore(t)
	changed, stop := s.Watch()
	defer stop()
	before := s.hub.LatestSeq()
	if _, err := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "p"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-changed:
	default:
		t.Fatal("a new task is no change")
	}
	if missed, tooOld := s.DeltasSince(before); tooOld || len(missed) == 0 {
		t.Errorf("the changes since then are %v, too old = %v", missed, tooOld)
	}
}

// --- Replay buffer and sequence ID tests ---

func TestDeltasSince_ReturnsMissedDeltas(t *testing.T) {
	s := newTestStore(t)
	dummy := &Task{}
	s.notify(dummy, false) // seq=1
	s.notify(dummy, false) // seq=2
	s.notify(dummy, false) // seq=3
	s.notify(dummy, false) // seq=4

	deltas, tooOld := s.DeltasSince(2)
	if tooOld {
		t.Error("expected tooOld=false")
	}
	if len(deltas) != 2 {
		t.Fatalf("expected 2 deltas, got %d", len(deltas))
	}
	if deltas[0].Seq != 3 || deltas[1].Seq != 4 {
		t.Errorf("unexpected seq values: %d, %d", deltas[0].Seq, deltas[1].Seq)
	}
}

func TestNotify_OverflowClosesChannel(t *testing.T) {
	s := newTestStore(t)
	ch, stop := s.Subscribe()
	dummy := &Task{}

	const total = 257
	done := make(chan struct{})
	go func() {
		for range total {
			s.notify(dummy, false)
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("notify calls blocked unexpectedly on overflow")
	}

	closed := false
	timeout := time.After(time.Second)
	for !closed {
		select {
		case _, ok := <-ch:
			if !ok {
				closed = true
			}
		case <-timeout:
			t.Fatal("timed out waiting for channel to be closed after overflow")
		}
	}

	stop()

	ch2, stop := s.Subscribe()
	defer stop()
	s.notify(dummy, false)
	select {
	case sd, ok := <-ch2:
		if !ok {
			t.Error("fresh subscriber channel closed unexpectedly")
		}
		if sd.Value.Task == nil {
			t.Error("expected non-nil task in delta on fresh subscriber")
		}
	case <-time.After(time.Second):
		t.Error("fresh subscriber did not receive notification after overflow eviction")
	}
}

func TestListTasksAndSeq_ConsistentView(t *testing.T) {
	s := newTestStore(t)
	task, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "hi"})

	tasks, seq, err := s.ListTasksAndSeq(bg(), nil, false)
	if err != nil {
		t.Fatalf("ListTasksAndSeq: %v", err)
	}
	if len(tasks) == 0 {
		t.Fatal("expected at least one task")
	}
	if seq < 1 {
		t.Errorf("expected seq >= 1, got %d", seq)
	}

	_ = s.UpdateTaskStatus(bg(), task.ID, "in_progress")
	_, seq2, _ := s.ListTasksAndSeq(bg(), nil, false)
	if seq2 <= seq {
		t.Errorf("expected seq2 (%d) > seq (%d) after status update", seq2, seq)
	}
}

// Whoever was too slow for the changes stops as everybody does, and maybe more than once.
func TestStore_Subscribers(t *testing.T) {
	s := newTestStore(t)
	want := func(n int) {
		t.Helper()
		if got := s.Subscribers(); got != n {
			t.Errorf("%d subscribers, want %d", got, n)
		}
	}
	want(0)
	_, stopOne := s.Subscribe()
	_, stopTwo := s.Subscribe()
	want(2)
	for range 300 {
		s.notify(&Task{}, false)
	}
	stopOne()
	stopOne()
	want(1)
	stopTwo()
	want(0)
}

// Everybody who hears of a change reads the same task, which the store does not change any more.
func TestSubscribe_ATaskStaysAsItWas(t *testing.T) {
	s := newTestStore(t)
	task, err := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "p", Tags: []string{"one"}})
	if err != nil {
		t.Fatal(err)
	}
	changes, stop := s.Subscribe()
	defer stop()
	before := s.hub.LatestSeq()
	for _, tag := range []string{"two", "three"} {
		if err := s.UpdateTaskTags(bg(), task.ID, []string{tag}); err != nil {
			t.Fatal(err)
		}
	}
	missed, tooOld := s.DeltasSince(before)
	if tooOld || len(missed) != 2 {
		t.Fatalf("the changes since then are %v, too old = %v", missed, tooOld)
	}
	for i, tag := range []string{"two", "three"} {
		heard := (<-changes).Value.Task
		if heard != missed[i].Value.Task || !slices.Equal(heard.Tags, []string{tag}) {
			t.Errorf("change %d has the tags %v and %v, want %s", i, heard.Tags, missed[i].Value.Task.Tags, tag)
		}
	}
}
