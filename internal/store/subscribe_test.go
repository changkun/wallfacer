// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Tests for subscribe.go: Subscribe, Unsubscribe, and notify.
package store

import (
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

	id, ch := s.Subscribe()
	defer s.Unsubscribe(id)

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
	id, ch := s.Subscribe()
	s.Unsubscribe(id)

	_, _ = s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "p"})

	select {
	case <-ch:
		t.Error("should not receive notification after unsubscribe")
	case <-time.After(20 * time.Millisecond):
	}
}

func TestNotify_DeltaContainsCorrectTask(t *testing.T) {
	s := newTestStore(t)
	_, ch := s.Subscribe()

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

func TestSubscribe_DeltaPayloadIsIsolatedFromStoreAndReplay(t *testing.T) {
	s := newTestStore(t)
	task, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "hello"})

	s.mu.Lock()
	want := setTaskCloneFixture(t, s.tasks[task.ID])
	s.mu.Unlock()

	id, ch := s.Subscribe()
	defer s.Unsubscribe(id)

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

	mutateTaskCloneForIsolation(first.Value.Task)

	got, err := s.GetTask(bg(), task.ID)
	if err != nil {
		t.Fatalf("GetTask after delta mutation: %v", err)
	}
	assertTaskMatchesSnapshot(t, got, want)

	replayed, tooOld := s.DeltasSince(first.Seq - 1)
	if tooOld {
		t.Fatal("unexpected replay gap")
	}
	if len(replayed) != 1 {
		t.Fatalf("expected 1 replayed delta, got %d", len(replayed))
	}
	assertTaskMatchesSnapshot(t, replayed[0].Value.Task, want)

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
	if second.Value.Task.RefineSessions[0].Messages[0].Content != want.RefineSessions[0].Messages[0].Content {
		t.Fatalf("second delta refinement message = %q, want %q", second.Value.Task.RefineSessions[0].Messages[0].Content, want.RefineSessions[0].Messages[0].Content)
	}
	if second.Value.Task.WorktreePaths["/repo"] != want.WorktreePaths["/repo"] {
		t.Fatalf("second delta worktree path = %q, want %q", second.Value.Task.WorktreePaths["/repo"], want.WorktreePaths["/repo"])
	}
}

// --- SubscribeWake / UnsubscribeWake tests ---

func TestSubscribeWake_ReceivesSignal(t *testing.T) {
	s := newTestStore(t)
	id, ch := s.SubscribeWake()
	defer s.UnsubscribeWake(id)

	dummy := &Task{}
	s.notify(dummy, false)

	select {
	case <-ch:
	case <-time.After(time.Second):
		t.Error("expected wake signal after notify, timed out")
	}
}

func TestUnsubscribeWake_StopsSignals(t *testing.T) {
	s := newTestStore(t)
	id, ch := s.SubscribeWake()
	s.UnsubscribeWake(id)

	dummy := &Task{}
	s.notify(dummy, false)

	select {
	case <-ch:
		t.Error("should not receive wake signal after UnsubscribeWake")
	case <-time.After(20 * time.Millisecond):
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
	_, ch := s.Subscribe()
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

	if count := s.SubscriberCount(); count != 0 {
		t.Errorf("expected SubscriberCount=0 after eviction, got %d", count)
	}

	id2, ch2 := s.Subscribe()
	defer s.Unsubscribe(id2)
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

func TestStore_SubscriberCount(t *testing.T) {
	s := newTestStore(t)
	if n := s.SubscriberCount(); n != 0 {
		t.Errorf("initial SubscriberCount = %d, want 0", n)
	}

	id1, _ := s.Subscribe()
	if n := s.SubscriberCount(); n != 1 {
		t.Errorf("after first subscribe, SubscriberCount = %d, want 1", n)
	}

	id2, _ := s.Subscribe()
	if n := s.SubscriberCount(); n != 2 {
		t.Errorf("after second subscribe, SubscriberCount = %d, want 2", n)
	}

	s.Unsubscribe(id1)
	if n := s.SubscriberCount(); n != 1 {
		t.Errorf("after first unsubscribe, SubscriberCount = %d, want 1", n)
	}

	s.Unsubscribe(id2)
	if n := s.SubscriberCount(); n != 0 {
		t.Errorf("after second unsubscribe, SubscriberCount = %d, want 0", n)
	}
}
