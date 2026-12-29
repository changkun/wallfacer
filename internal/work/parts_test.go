// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package work_test

import (
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

// part gives a task a part with this status, which has a working copy unless it is in the
// backlog.
func (b *bench) part(lead uuid.UUID, name string, status store.TaskStatus) uuid.UUID {
	b.t.Helper()
	ctx := b.t.Context()
	part, err := b.tasks.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
		Prompt: "do " + name, Kind: store.TaskKindPart, Part: &store.Part{Lead: lead, Name: name, Reads: true},
	})
	must(b.t, err)
	if status != store.TaskStatusBacklog {
		must(b.t, b.tasks.UpdateTaskWorktrees(ctx, part.ID, map[string]string{"/repo": "/copy-of-" + name}, "task/"+name))
		must(b.t, b.tasks.ForceUpdateTaskStatus(ctx, part.ID, status))
	}
	return part.ID
}

// split puts a task on the board that waits for its parts: one works, one is done and one has not
// begun.
func (b *bench) split() (lead, works, done, queued uuid.UUID) {
	b.t.Helper()
	lead = b.task(store.TaskStatusWaiting)
	return lead, b.part(lead, "works", store.TaskStatusInProgress), b.part(lead, "done", store.TaskStatusDone), b.part(lead, "queued", store.TaskStatusBacklog)
}

// Whoever ends a task ends its parts, and leaves no agent and no working copy of them.
func TestEnd_OfATaskWithParts(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		end  func(*bench, uuid.UUID) error
		want []string
	}{
		"cancel": {
			func(b *bench, id uuid.UUID) error { _, err := b.Cancel(t.Context(), id); return err },
			[]string{"stops", "waiting to cancelled by user", "stops", "cleans up", "cleans up", "cleans up"},
		},
		"discard": {
			func(b *bench, id uuid.UUID) error { return b.Discard(t.Context(), id, "") },
			[]string{"waiting to cancelled by user", "waiting to the trash by user", "stops", "stops", "cleans up", "cleans up", "cleans up"},
		},
		"begin again": {
			func(b *bench, id uuid.UUID) error { return b.BeginAgain(t.Context(), id, "", true) },
			[]string{"stops", "cleans up", "cleans up", "cleans up", "waiting to backlog by user"},
		},
	} {
		b := newBench(t)
		lead, works, _, _ := b.split()
		must(t, tt.end(b, lead))
		b.heard(tt.want...)
		if parts := b.tasks.PartsOf(t.Context(), lead); name != "cancel" && len(parts) != 0 {
			t.Errorf("%s: the task has %d parts still", name, len(parts))
		}
		if name == "cancel" && b.now(works).Status != store.TaskStatusCancelled {
			t.Errorf("%s: the part that worked is %s", name, b.now(works).Status)
		}
	}
}

// The person stops a task together with its parts, and one part for good.
func TestStop(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	lead, works, done, queued := b.split()
	must(t, b.Stop(t.Context(), lead))
	b.heard("stops", "stops") // the agent of the task, and the one of the part that works
	if !b.now(lead).IsStopped() || !b.now(works).IsStopped() || len(b.tasks.ReadyParts(t.Context())) != 0 {
		t.Error("the task or a part of it goes on")
	}

	must(t, b.Stop(t.Context(), queued))
	must(t, b.Stop(t.Context(), works))
	b.heard("stops", "backlog to cancelled by user", "stops", "in_progress to cancelled by user", "cleans up")
	b.refused(b.Stop(t.Context(), done), &work.StatusError{Status: store.TaskStatusDone})
	b.refused(b.Stop(t.Context(), lead), store.ErrNotWorking) // no part goes on
	b.refused(b.Stop(t.Context(), uuid.New()), store.ErrTaskNotFound)
}

// Work of which a part is not finished is not checked, not synced and does not land.
func TestJudge_OfATaskWithOpenParts(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	lead, works, _, queued := b.split()
	judge := map[string]func() error{
		"accept": func() error { return b.Accept(t.Context(), b.now(lead), store.Acceptance{By: store.TriggerUser}) },
		"review": func() error { return b.Review(t.Context(), lead, hooks.OneReviewer) },
		"sync":   func() error { return b.Sync(t.Context(), b.now(lead), store.TriggerUser, func() {}) },
		"host":   func() error { return b.HostHasDecided(t.Context(), lead, "news") },
	}
	for name, do := range judge {
		err := do()
		if b.refused(err, work.ErrPartsOpen); !work.IsRefusal(err) {
			t.Errorf("%s: %v is a fault", name, err)
		}
	}
	b.heard()
	must(t, b.tasks.ForceUpdateTaskStatus(t.Context(), works, store.TaskStatusDone))
	must(t, b.tasks.CancelTask(t.Context(), queued))
	must(t, judge["accept"]())
	b.heard("waiting to committing by user", "lands")
}

// What a person writes to a part that is over goes to its lead, which can do something about it.
func TestTell_APartThatIsOver(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	lead, works, done, _ := b.split()
	goesOn, err := b.Tell(t.Context(), works, says("Use a map."))
	must(t, err)
	if goesOn || len(b.now(works).Inbox) != 1 {
		t.Errorf("the part goes on: %t, and has %+v", goesOn, b.now(works).Inbox)
	}
	goesOn, err = b.Tell(t.Context(), done, says("Look in docs too."))
	must(t, err)
	if inbox := b.now(lead).Inbox; !goesOn || len(inbox) != 1 || inbox[0].Text != `About the part "done": Look in docs too.` {
		t.Errorf("the lead goes on: %t, and has %+v", goesOn, inbox)
	}
	b.heard("waiting to in_progress by feedback", "runs")
}
