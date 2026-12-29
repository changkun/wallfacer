// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
)

// quietFor has the runner end agents that print nothing for so long.
func quietFor(limit time.Duration) func(*runner.RunnerConfig) {
	return func(c *runner.RunnerConfig) { c.Silence = limit }
}

// TestEdge_AnAgentThatHangsIsEnded checks an agent that prints nothing any more: the
// task waits for its person, says why, and can be sent on.
func TestEdge_AnAgentThatHangsIsEnded(t *testing.T) {
	t.Parallel()
	for name, steps := range map[string]string{
		"one agent":        "",
		"steps":            "  - agent_slug: writer\n  - agent_slug: checker\n",
		"an optional step": "  - agent_slug: writer\n    optional: true\n  - agent_slug: checker\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			hangs := reply{Hold: true, Stdout: started}
			var b *bench
			var task *store.Task
			if steps == "" {
				b = newBench(t, []string{t.TempDir()}, taskRules(hangs), quietFor(50*time.Millisecond))
				task = b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{})
			} else {
				b = newBench(t, []string{runner.NewRepo(t)}, crewRules(hangs, says("too late")), crewOf(t, steps), quietFor(50*time.Millisecond))
				task = b.addCrewTask(store.TaskCreateOptions{})
			}
			task = b.run(task)
			if task.Status != store.TaskStatusWaiting || task.FailureCategory != store.FailureCategorySilent || !task.IsCutOff() {
				t.Fatalf("status %s, category %q, want a task that waits because its agent was silent", task.Status, task.FailureCategory)
			}
			if task.Turns != 1 {
				t.Errorf("%d agents ran, want one", task.Turns)
			}
			if got := b.events(task, store.EventTypeSystem); !strings.Contains(got, "The agent did not respond for 50ms and was stopped.") {
				t.Errorf("events = %s, want the reason", got)
			}
			posted, err := b.store.Post(t.Context(), task.ID, store.Message{From: store.Sender{Kind: store.FromPerson}, Text: "go on"})
			if err != nil || !posted.Starts {
				t.Fatalf("a message starts the agent: %t, %v", posted.Starts, err)
			}
			if task = b.task(task); task.Status != store.TaskStatusInProgress || task.FailureCategory != "" {
				t.Errorf("status %s, category %q, want a task that goes on", task.Status, task.FailureCategory)
			}
		})
	}
}

// TestReview_AReviewerThatHangsFindsNothing checks that the end of a silent reviewer says nothing
// about the work.
func TestReview_AReviewerThatHangsFindsNothing(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, taskRules(reply{Hold: true}), quietFor(50*time.Millisecond))
	task, _ := b.addWorktreeTask(store.TaskStatusWaiting)
	if err := b.store.UpdateTaskResult(t.Context(), task.ID, "done", "s1", "end_turn", 1); err != nil {
		t.Fatal(err)
	}
	task = b.review(task, hooks.OneReviewer)
	if task.Status != store.TaskStatusWaiting || outcomes(task) != "Review: impossible" || text(task.Result) != "done" || task.IsCutOff() {
		t.Errorf("status %s, runs %s, result %q, cut off %t, want finished work without a verdict", task.Status, outcomes(task), text(task.Result), task.IsCutOff())
	}
}

// TestEdge_AnAgentThatPrintsIsNotEnded checks that the guard measures silence: an agent
// that works for longer and prints now and then comes to its end.
func TestEdge_AnAgentThatPrintsIsNotEnded(t *testing.T) {
	t.Parallel()
	const limit = 3 * time.Second // more than a launch and a line take on a busy computer
	talks := says("done")
	talks.Talk = int((limit + time.Second) / (50 * time.Millisecond))
	b := newBench(t, []string{t.TempDir()}, taskRules(talks), quietFor(limit))
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{}))
	if task.Status != store.TaskStatusWaiting || text(task.Result) != "done" || task.IsCutOff() {
		t.Errorf("status %s, result %q, category %q, want the answer", task.Status, text(task.Result), task.FailureCategory)
	}
}
