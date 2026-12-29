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

func (b *bench) test(seen *store.Task, by store.Trigger) error {
	return b.Test(b.t.Context(), seen, by, "Judge it.", "A test was started.")
}

func (b *bench) sync(seen *store.Task) error {
	return b.Sync(b.t.Context(), seen, store.TriggerSync, func() { b.agents.note("ended") })
}

func (b *bench) accept(seen *store.Task) error {
	return b.Accept(b.t.Context(), seen, store.Acceptance{By: store.TriggerUser}, "It is good.")
}

func TestTest_HasTheWorkJudged(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	id := b.task(store.TaskStatusWaiting)
	must(t, b.test(b.now(id), store.TriggerUser))
	if task := b.now(id); task.Status != store.TaskStatusInProgress || !task.IsTestRun {
		t.Errorf("the task is %s, tested: %t", task.Status, task.IsTestRun)
	}
	b.heard("waiting to in_progress by user", "tests: Judge it.")
	b.wantHistory(id, "span_end feedback_waiting", "waiting to in_progress by user", "A test was started.")
}

func TestTest_ByItselfNeedsRoom(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		tests, server int
		by            store.Trigger
		full          bool
	}{
		"as many tests as may run":           {tests: 1, by: store.TriggerAutoTest, full: true},
		"as many agents as the server bears": {tests: 5, server: 1, by: store.TriggerAutoTest, full: true},
		"room":                               {tests: 5, server: 2, by: store.TriggerAutoTest},
		"a person who wants it":              {tests: 1, server: 1, by: store.TriggerUser},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newBench(t)
			b.most, b.mostTests, b.agents.most = 0, tc.tests, tc.server
			running, id := b.task(store.TaskStatusWaiting), b.task(store.TaskStatusWaiting)
			must(t, b.test(b.now(running), store.TriggerUser))
			b.agents.heard()
			err := b.test(b.now(id), tc.by)
			if tc.full {
				b.refused(err, &work.NoRoomError{Limit: 1})
				return
			}
			must(t, err)
		})
	}
}

// A task that waits and is marked as being tested would never be tested.
func TestTest_ThatCannotBeginLeavesNoMark(t *testing.T) {
	t.Parallel()
	for saves := range 2 {
		b := newBench(t)
		id := b.task(store.TaskStatusWaiting)
		seen := b.now(id)
		b.disk.fullOnceAfter(saves)
		b.refused(b.test(seen, store.TriggerUser), errFull)
		if task := b.now(id); task.Status != store.TaskStatusWaiting || task.IsTestRun {
			t.Errorf("after %d saves the task is %s, tested: %t", saves, task.Status, task.IsTestRun)
		}
	}
}

func TestSync_OfATaskThatHasStopped(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	for _, status := range []store.TaskStatus{store.TaskStatusWaiting, store.TaskStatusFailed} {
		id := b.task(status)
		must(t, b.sync(b.now(id)))
		b.heard(string(status)+" to in_progress by sync", "syncs, then "+string(status), "ended")
		b.wantHistory(id, string(status)+" to in_progress by sync") // it does not stop waiting for its person
	}
	id := b.task(store.TaskStatusWaiting)
	seen := b.now(id)
	b.disk.fullAfter(0)
	b.refused(b.sync(seen), errFull)
}

func TestAccept_PutsTheWorkIntoTheLine(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	id := b.task(store.TaskStatusWaiting)
	must(t, b.accept(b.now(id)))
	b.heard("waiting to committing by user", "lands")
	b.wantHistory(id, "It is good.", "span_end feedback_waiting", "waiting to committing by user")
	id = b.task(store.TaskStatusWaiting)
	seen := b.now(id)
	b.disk.fullAfter(0)
	b.refused(b.accept(seen), errFull)
}

func TestHostHasDecided_PutsTheWorkIntoTheLineAgain(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	id := b.task(store.TaskStatusFailed)
	must(t, b.HostHasDecided(t.Context(), id, "merged:PR_8"))
	b.heard("failed to committing by system", "lands")
	b.refused(b.HostHasDecided(t.Context(), id, "merged:PR_8"), store.ErrNotWaiting)
	b.refused(b.HostHasDecided(t.Context(), uuid.New(), "merged:PR_8"), store.ErrTaskNotFound)
}

// What somebody found out about a task holds for no other work, whatever they want to do.
func TestSeen_IsNotAnotherTaskByNow(t *testing.T) {
	t.Parallel()
	for name, act := range map[string]func(*bench, *store.Task) error{
		"test":           func(b *bench, seen *store.Task) error { return b.test(seen, store.TriggerUser) },
		"test by itself": func(b *bench, seen *store.Task) error { return b.test(seen, store.TriggerAutoTest) },
		"sync":           (*bench).sync,
		"accept":         (*bench).accept,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newBench(t)
			id := b.task(store.TaskStatusWaiting)
			seen := b.now(id)
			must(t, b.tasks.UpdateTaskResult(t.Context(), id, "other work", "sess-1", "end_turn", 2))
			b.refused(act(b, seen), work.ErrChanged)
			if got := b.now(id).Status; got != store.TaskStatusWaiting {
				t.Errorf("the task is %s", got)
			}
			must(t, b.tasks.DeleteTask(t.Context(), id, ""))
			b.refused(act(b, seen), store.ErrTaskNotFound)
			b.refused(act(b, b.now(b.task(store.TaskStatusBacklog))), &work.StatusError{Status: store.TaskStatusBacklog})
		})
	}
}

// Whoever syncs a task that is synced already gets to know that.
func TestSync_SaysThatATaskIsAtWork(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	seen := b.now(b.task(store.TaskStatusWaiting))
	must(t, b.sync(seen))
	b.agents.heard()
	b.refused(b.sync(seen), &work.StatusError{Status: store.TaskStatusInProgress})
}

func TestRunHook_Again(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	id := b.task(store.TaskStatusWaiting)
	must(t, b.tasks.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusInProgress))
	for range 2 {
		_, err := b.tasks.EndHooksFailed(t.Context(), id, "It fails.", 5)
		must(t, err)
	}
	run, err := b.tasks.BeginHook(t.Context(), id, store.HookRun{Name: "make check", Moment: hooks.Done, Of: "make-check"})
	must(t, err)
	b.refused(b.RunHook(t.Context(), id, run), &work.StatusError{Status: store.TaskStatusInProgress})
	must(t, b.tasks.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusWaiting))
	b.agents.heard()
	b.refused(b.RunHook(t.Context(), id, "another"), work.ErrNotRepeatable)
	must(t, b.RunHook(t.Context(), id, run))
	b.heard("waiting to in_progress by user", "hooks: make-check")
	if task := b.now(id); task.Status != store.TaskStatusInProgress || task.HookRounds != 0 {
		t.Errorf("the task is %s after %d rounds, want the count to begin again", task.Status, task.HookRounds)
	}
}

func TestReview(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	id := b.task(store.TaskStatusWaiting)
	must(t, b.Review(t.Context(), id, hooks.Consensus))
	b.heard("waiting to in_progress by user", "review: consensus")
	b.refused(b.Review(t.Context(), id, hooks.OneReviewer), &work.StatusError{Status: store.TaskStatusInProgress})

	run, err := b.tasks.BeginHook(t.Context(), id, store.HookRun{Kind: hooks.Review, Moment: hooks.Landing, Method: hooks.Consensus})
	must(t, err)
	must(t, b.tasks.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusWaiting))
	must(t, b.RunHook(t.Context(), id, run))
	b.heard("waiting to in_progress by user", "review: consensus")
}
