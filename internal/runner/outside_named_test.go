// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/store"
)

// TestEdge_WhatATaskNames names tasks and a spec in the prompt of a task and in messages to it.
// The agent learns how they are and where, once in a conversation while nothing changes, and all
// of it again in a new one.
func TestEdge_WhatATaskNames(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	spectest.Write(t, repo, "specs/export.md", "---\ntitle: Export format\nstatus: validated\n---\n\nText.\n")
	b, _, _ := newManagedBench(t, repo, among(rule{Match: "", Replies: slices.Repeat([]reply{says("ok")}, 4)}))
	other := b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{Title: "Rate limit", CreatedBy: "bob"})
	secret := b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{Title: "A secret", CreatedBy: "alice"})
	link := "[the limit](task:" + other.ID.String()[:8] + ")"
	const aboutSpec = `The spec "Export format" is in the file specs/export.md.`
	about := `The task "Rate limit" (` + other.ID.String()[:8] + `): `

	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{
		Prompt: "As " + link + " and [the format](spec:specs/export.md), not [that](task:" + secret.ID.String() + ")", CreatedBy: "bob",
	}))
	if told := b.told(0); strings.Count(told, about+"backlog.") != 1 || strings.Count(told, aboutSpec) != 1 || strings.Contains(told, "A secret") {
		t.Errorf("the agent is told %q, want the task and the spec once, and nothing of the task of another person", told)
	}

	b.tell(task, "Look at "+link+" again")
	if told := b.told(1); strings.Contains(told, about) || strings.Contains(told, aboutSpec) || !strings.Contains(told, link) {
		t.Errorf("the agent is told %q, want only the message", told)
	}

	if err := b.store.ForceUpdateTaskStatus(t.Context(), other.ID, store.TaskStatusCancelled); err != nil {
		t.Fatal(err)
	}
	b.tell(task, "And now?")
	if told := b.told(2); !strings.Contains(told, about+"cancelled.") || strings.Contains(told, aboutSpec) {
		t.Errorf("the agent is told %q, want that the task it was told of is another way", told)
	}

	for agent := range b.task(task).Conversations {
		if err := b.store.KeepConversation(t.Context(), task.ID, agent, store.Conversation{}); err != nil {
			t.Fatal(err)
		}
	}
	b.tell(task, "Go on")
	if told := b.told(3); !strings.Contains(told, about+"cancelled.") || !strings.Contains(told, aboutSpec) {
		t.Errorf("the agent of a new conversation is told %q, want all of it", told)
	}
}
