// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package work_test

import (
	"testing"

	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

func TestStartWhenReady_WaitsForWhatComesFirst(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	first := b.task(store.TaskStatusWaiting)
	made, err := b.Create(t.Context(), store.TriggerChat, work.WhenReady, store.TaskCreateOptions{Prompt: "Write the export", DependsOn: []string{first.String()}})
	must(t, err)
	id := made[0].ID
	if made[0].Status != store.TaskStatusBacklog || made[0].StartsWhenReady != store.TriggerChat {
		t.Fatalf("the task is %s and starts by %q", made[0].Status, made[0].StartsWhenReady)
	}
	b.heard(" to backlog by chat")

	must(t, b.Unqueue(t.Context(), id))
	if by := b.now(id).StartsWhenReady; by != "" {
		t.Errorf("a task that was taken back still starts by %q", by)
	}
	must(t, b.StartWhenReady(t.Context(), id, store.TriggerChat))
	must(t, b.Start(t.Context(), id, store.TriggerAutoPromote, nil)) // which asks first whether it is ready
	b.heard("backlog to in_progress by chat", "runs")
	if by := b.now(id).StartsWhenReady; by != "" {
		t.Errorf("a task that has started starts once more by %q", by)
	}
	b.wantHistory(id, " to backlog by chat", "Starts when the tasks that block it are merged.", "Removed from the queue.",
		"Starts when the tasks that block it are merged.", "backlog to in_progress by chat")
}

// Whoever starts such a task before that has started it.
func TestStartWhenReady_StartedByAPersonBefore(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	first := b.task(store.TaskStatusWaiting)
	made, err := b.Create(t.Context(), store.TriggerChat, work.WhenReady, store.TaskCreateOptions{Prompt: "Write the export", DependsOn: []string{first.String()}})
	must(t, err)
	b.heard(" to backlog by chat")
	must(t, b.Start(t.Context(), made[0].ID, store.TriggerUser, nil))
	b.heard("backlog to in_progress by user", "runs")
}

func TestStartWhenReady_BeginsAtOnceWhenItCan(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	id := b.task(store.TaskStatusBacklog)
	must(t, b.StartWhenReady(t.Context(), id, store.TriggerChat))
	b.heard("backlog to in_progress by chat", "runs")
	b.refused(b.StartWhenReady(t.Context(), id, store.TriggerChat), &work.StatusError{Status: store.TaskStatusInProgress})
}

// Whoever starts it, it starts when there is room. A person has a place in the queue.
func TestStartWhenReady_WaitsForRoom(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.most = 1
	b.task(store.TaskStatusInProgress)
	byChat, byPerson := b.task(store.TaskStatusBacklog), b.task(store.TaskStatusBacklog)
	must(t, b.StartWhenReady(t.Context(), byChat, store.TriggerChat))
	must(t, b.StartWhenReady(t.Context(), byPerson, store.TriggerUser))
	b.heard()
	if now := b.now(byChat); now.StartsWhenReady != store.TriggerChat || now.QueuedAt != nil {
		t.Errorf("the task of the chat starts by %q, queued at %v", now.StartsWhenReady, now.QueuedAt)
	}
	if now := b.now(byPerson); now.StartsWhenReady != "" || now.QueuedAt == nil {
		t.Errorf("the task of the person starts by %q, queued at %v", now.StartsWhenReady, now.QueuedAt)
	}
	b.wantHistory(byChat, "Queued. Starts when another task ends.")
}
