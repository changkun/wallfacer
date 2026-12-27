// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store_test

import (
	"errors"
	"slices"
	"testing"

	"latere.ai/x/wallfacer/internal/store"
)

// must fails the test when one of the writes did.
func must(t *testing.T, errs ...error) {
	t.Helper()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
}

// accepted is a task whose work is in the line.
func accepted(t *testing.T) *mailbox {
	t.Helper()
	b := newMailbox(t, store.TaskStatusWaiting)
	limit := 100
	must(t, b.EditTask(t.Context(), b.id, store.TaskEdit{Limits: store.TaskLimits{MaxInputTokens: &limit}}),
		b.Accept(t.Context(), b.id, store.Acceptance{By: store.TriggerUser, Message: "count signs"}),
		b.SetPlaces(t.Context(), b.id, map[string]store.LandingIn{"/repo": {Place: 1}}))
	return b
}

// Work that does not land goes to the agent and comes back to its old place,
// without a second acceptance and also over a restart.
func TestReturnToAgent(t *testing.T) {
	b := accepted(t)
	must(t, b.SetLandingStep(t.Context(), b.id, store.StepRebase),
		b.ReturnToAgent(t.Context(), b.id, fromWallfacer(store.AboutConflict, "it does not fit"), true))
	if task := b.task(); task.Status != store.TaskStatusInProgress || task.Landing.Step != "" || len(b.Line(t.Context())) != 0 {
		t.Fatalf("status %q, landing %+v, line %v", task.Status, task.Landing, b.Line(t.Context()))
	}
	b.wantWaiting("it does not fit")
	b.restart()
	must(t, b.UpdateTaskStatus(t.Context(), b.id, store.TaskStatusWaiting)) // a server that stopped hands it to its person
	if b.task().Landing != nil {
		t.Error("a task that waits still lands")
	}

	b = accepted(t)
	before := b.task().Landing
	must(t, b.ReturnToAgent(t.Context(), b.id, fromWallfacer(store.AboutConflict, "it does not fit"), true))
	if _, err := b.GiveMessages(t.Context(), b.id, 3); err != nil {
		t.Fatal(err)
	}
	must(t, b.MessagesRead(t.Context(), b.id))
	if next, err := b.EndTurn(t.Context(), b.id, 5); next != store.TaskStatusCommitting || err != nil {
		t.Fatalf("EndTurn = %q, %v, want the task to land", next, err)
	}
	after := b.task().Landing
	if !after.AcceptedAt.Equal(before.AcceptedAt) || after.Returned != 1 || after.Message != "count signs" {
		t.Errorf("landing = %+v, want that of %+v", after, before)
	}
}

// What a person says while the agent works on a conflict may change the work, so
// it is not landed without them. So does a turn that has not come to its end, and
// one that spent the limit of the task.
func TestLandingNeedsItsAcceptance(t *testing.T) {
	for name, during := range map[string]func(b *mailbox) error{
		"a person has written": func(b *mailbox) error {
			b.post(fromPerson("use a map"))
			_, err := b.GiveMessages(t.Context(), b.id, 4)
			return errors.Join(err, b.MessagesRead(t.Context(), b.id))
		},
		"the turn was stopped": func(b *mailbox) error { return b.GiveUpLanding(t.Context(), b.id) },
		"the limit is spent": func(b *mailbox) error {
			return b.AccumulateSubAgentUsage(t.Context(), b.id, store.SandboxActivityImplementation, store.TaskUsage{InputTokens: 100})
		},
	} {
		t.Run(name, func(t *testing.T) {
			b := accepted(t)
			must(t, b.ReturnToAgent(t.Context(), b.id, fromWallfacer(store.AboutConflict, "it does not fit"), true))
			_, err := b.GiveMessages(t.Context(), b.id, 3)
			must(t, err, b.MessagesRead(t.Context(), b.id), during(b))
			if next, err := b.EndTurn(t.Context(), b.id, 5); next != store.TaskStatusWaiting || err != nil {
				t.Errorf("EndTurn = %q, %v, want the task to wait", next, err)
			}
			if got := b.task().Landing; got != nil {
				t.Errorf("landing = %+v", got)
			}
		})
	}
	t.Run("a person has to look first", func(t *testing.T) {
		b := accepted(t)
		must(t, b.ReturnToAgent(t.Context(), b.id, fromWallfacer(store.AboutConflict, "it does not fit"), false))
		if task := b.task(); task.Status != store.TaskStatusInProgress || task.Landing != nil {
			t.Errorf("status %q, landing %+v", task.Status, task.Landing)
		}
	})
	t.Run("a person has written before the conflict", func(t *testing.T) {
		b := accepted(t)
		b.post(fromPerson("use a map"))
		must(t, b.ReturnToAgent(t.Context(), b.id, fromWallfacer(store.AboutConflict, "it does not fit"), true))
		if b.task().Landing != nil {
			t.Error("the task lands without its person")
		}
		b.wantWaiting("use a map", "it does not fit")
	})
}

// When one folder has the work, the others get it as well.
func TestTakeOut_AfterTheFirstFolder(t *testing.T) {
	b := accepted(t)
	must(t, b.LandedIn(t.Context(), b.id, "/repo", store.LandedCommits{Base: "a", Tip: "b"}))
	must(t, b.SetLandingStep(t.Context(), b.id, store.StepBase))
	if err := b.TakeOut(t.Context(), b.id); !errors.Is(err, store.ErrPublished) || b.task().Status != store.TaskStatusCommitting {
		t.Errorf("err = %v, status %q, want the task to stay", err, b.task().Status)
	}
}

func TestTakeOut(t *testing.T) {
	for step, late := range map[store.LandingStep]bool{
		"": false, store.StepCommit: false, store.StepBase: false, store.StepRebase: false, store.StepCheck: false,
		store.StepPublish: true, store.StepHere: true,
	} {
		b := accepted(t)
		must(t, b.SetLandingStep(t.Context(), b.id, step))
		err := b.TakeOut(t.Context(), b.id)
		if late && (!errors.Is(err, store.ErrPublished) || b.task().Status != store.TaskStatusCommitting) {
			t.Errorf("%q: err = %v, status %q, want the task to stay", step, err, b.task().Status)
		}
		if !late && (err != nil || b.task().Status != store.TaskStatusWaiting || b.task().Landing != nil) {
			t.Errorf("%q: err = %v, status %q, want the task to wait", step, err, b.task().Status)
		}
	}
	b := newMailbox(t, store.TaskStatusWaiting)
	if err := b.TakeOut(t.Context(), b.id); !errors.Is(err, store.ErrNotLanding) {
		t.Errorf("err = %v for a task that is not in the line", err)
	}
	if err := b.SetLandingStep(t.Context(), b.id, store.StepBase); !errors.Is(err, store.ErrNotLanding) {
		t.Errorf("err = %v for a step of a task that was taken out", err)
	}
}

// The reason stays on the task until it goes on, and a restart keeps it.
func TestStopLanding(t *testing.T) {
	b := accepted(t)
	must(t, b.StopLanding(t.Context(), b.id, store.LandingStop{Problem: store.ProblemInTheWay, Text: "a.go is in the way"}))
	b.restart()
	task := b.task()
	if task.Status != store.TaskStatusWaiting || task.Landing == nil || task.Landing.Stop == nil || task.Landing.Stop.Text != "a.go is in the way" {
		t.Fatalf("status %q, landing %+v", task.Status, task.Landing)
	}
	must(t, b.Accept(t.Context(), b.id, store.Acceptance{By: store.TriggerUser}))
	if got := b.task().Landing; got.Stop != nil {
		t.Errorf("accepted again, the task still has %+v", got.Stop)
	}
	must(t, b.StopLanding(t.Context(), b.id, store.LandingStop{Problem: store.ProblemOther, Text: "no"}))
	b.post(fromPerson("use a map"))
	if got := b.task().Landing; got != nil {
		t.Errorf("the agent works on what a person said, and the task still has %+v", got)
	}
}

// Work in a pull request was accepted and stays so: what its agent changes after a
// review goes there again, also when a person has asked for it, and a restart
// forgets nothing.
func TestWaitForHost(t *testing.T) {
	b := accepted(t)
	first := b.task().Landing.AcceptedAt
	must(t, b.ReturnToAgent(t.Context(), b.id, fromWallfacer(store.AboutConflict, "it does not fit"), true),
		b.SetPull(t.Context(), b.id, "/repo", store.PullRef{ID: "P7", Number: 7, Head: "c1"}))
	_, err := b.EndTurn(t.Context(), b.id, 5)
	must(t, err, b.MessagesRead(t.Context(), b.id))
	must(t, b.UpdateTaskStatus(t.Context(), b.id, store.TaskStatusWaiting), b.Accept(t.Context(), b.id, store.Acceptance{By: store.TriggerUser, Message: "count signs"}),
		b.WaitForHost(t.Context(), b.id))
	b.restart()
	task := b.task()
	if task.Status != store.TaskStatusWaiting || task.Landing == nil || !task.Landing.OnHost || task.Landing.Message != "" || task.Landing.AcceptedAt.Before(first) {
		t.Fatalf("status %q, landing %+v", task.Status, task.Landing)
	}
	if task.Pulls["/repo"].Head != "c1" || len(b.Line(t.Context())) != 0 {
		t.Errorf("pull requests %+v, line %v", task.Pulls, b.Line(t.Context()))
	}

	b.post(fromPerson("use a map"))
	_, err = b.GiveMessages(t.Context(), b.id, 3)
	must(t, err, b.MessagesRead(t.Context(), b.id))
	if next, err := b.EndTurn(t.Context(), b.id, 5); next != store.TaskStatusCommitting || err != nil || !b.task().Landing.OnHost {
		t.Fatalf("EndTurn = %q, %v, landing %+v, want the task to land again", next, err, b.task().Landing)
	}
	must(t, b.Landed(t.Context(), b.id))
	if task := b.task(); task.Status != store.TaskStatusDone || task.Landing != nil {
		t.Errorf("status %q, landing %+v", task.Status, task.Landing)
	}
}

// A pull request can be opened by hand, and merged after the agent has failed.
func TestHostHasDecided(t *testing.T) {
	for _, status := range []store.TaskStatus{store.TaskStatusWaiting, store.TaskStatusFailed} {
		b := newMailbox(t, status)
		must(t, b.HostHasDecided(t.Context(), b.id, "merged:c1"))
		if task := b.task(); task.Status != store.TaskStatusCommitting || task.Landing == nil || task.Landing.AcceptedAt.IsZero() || !task.Landing.OnHost ||
			!task.Landing.ByMerge || !slices.Contains(task.Told, "merged:c1") {
			t.Errorf("after %q: status %q, landing %+v", status, task.Status, task.Landing)
		}
		if err := b.HostHasDecided(t.Context(), b.id, "merged:c1"); !errors.Is(err, store.ErrNotWaiting) {
			t.Errorf("err = %v for a task that lands", err)
		}
	}
	b := accepted(t)
	must(t, b.WaitForHost(t.Context(), b.id))
	since := b.task().Landing.AcceptedAt
	must(t, b.HostHasDecided(t.Context(), b.id, "merged:c1"))
	if got := b.task().Landing; !got.AcceptedAt.Equal(since) || got.ByMerge {
		t.Errorf("the landing is %+v, want the one that was accepted at %v", got, since)
	}
	must(t, b.StopLanding(t.Context(), b.id, store.LandingStop{Problem: store.ProblemClosed, Text: "closed"}), b.HostHasDecided(t.Context(), b.id, "merged:c1"))
	if got := b.task().Landing; got.Stop != nil {
		t.Errorf("reopened and merged, the task still has %+v", got.Stop)
	}
}

func TestLandedIn(t *testing.T) {
	b := accepted(t)
	must(t, b.LandedIn(t.Context(), b.id, "/repo", store.LandedCommits{Base: "b1", Tip: "t1"}),
		b.LandedIn(t.Context(), b.id, "/other", store.LandedCommits{Base: "b9"}),
		// The next try has nothing to add to the first folder.
		b.LandedIn(t.Context(), b.id, "/repo", store.LandedCommits{Base: "t1"}),
		b.LandedIn(t.Context(), b.id, "/folder", store.LandedCommits{Tip: "c1", Diff: "+a"}),
		b.Landed(t.Context(), b.id))
	task := b.task()
	if task.Status != store.TaskStatusDone || task.Landing != nil {
		t.Errorf("status %q, landing %+v", task.Status, task.Landing)
	}
	if task.BaseCommitHashes["/repo"] != "b1" || task.CommitHashes["/repo"] != "t1" || task.BaseCommitHashes["/other"] != "b9" ||
		task.CommitHashes["/other"] != "" || task.SnapshotDiffs["/folder"] != "+a" {
		t.Errorf("bases %v, commits %v, diffs %v", task.BaseCommitHashes, task.CommitHashes, task.SnapshotDiffs)
	}
}

func TestLine(t *testing.T) {
	b := newMailbox(t, store.TaskStatusWaiting)
	second, err := b.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "more"})
	must(t, err)
	must(t, b.ForceUpdateTaskStatus(t.Context(), second.ID, store.TaskStatusCommitting),
		b.Accept(t.Context(), b.id, store.Acceptance{By: store.TriggerUser}),
		b.SetTargets(t.Context(), b.id, map[string]string{"/repo": "main"}),
		b.SetPlaces(t.Context(), b.id, map[string]store.LandingIn{"/repo": {Place: 2, Held: true}, "/site": {Place: 1}}),
		b.SetPlaces(t.Context(), second.ID, map[string]store.LandingIn{"/repo": {Place: 1}}),
		b.SetLandingStep(t.Context(), second.ID, store.StepCheck))
	want := []store.InLine{
		{Task: second.ID, Folder: "/repo", Place: 1, Step: store.StepCheck},
		{Task: b.id, Folder: "/site", Place: 1},
		{Task: b.id, Folder: "/repo", Target: "main", Place: 2, Held: true},
	}
	got := b.Line(t.Context())
	if len(got) != len(want) {
		t.Fatalf("line = %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("place %d is %+v, want %+v", i, got[i], want[i])
		}
	}
}

// Tasks from before there was a line.
func TestOldTaskHasALanding(t *testing.T) {
	b := oldTask(t, `"schema_version":4,"status":"committing","worktree_paths":{"/repo":"/wt"}`)
	for range 2 {
		task := b.task()
		if task.Status != store.TaskStatusCommitting || task.Landing == nil || task.Landing.AcceptedAt.Year() != 2026 || task.Landing.AcceptedAt.Minute() != 5 {
			t.Errorf("status %q, landing %+v, want it accepted when it was stored last", task.Status, task.Landing)
		}
		b.restart()
	}

	b = oldTask(t, `"schema_version":4,"status":"failed","failure_category":"commit_error","worktree_paths":{"/repo":"/wt"}`)
	for range 2 {
		task := b.task()
		if task.Status != store.TaskStatusWaiting || task.FailureCategory != "" || task.Landing == nil || task.Landing.Stop == nil {
			t.Errorf("status %q (%s), landing %+v, want the work to wait for its person", task.Status, task.FailureCategory, task.Landing)
		}
		b.restart()
	}
	must(t, b.Accept(t.Context(), b.id, store.Acceptance{By: store.TriggerUser}))

	b = oldTask(t, `"schema_version":4,"status":"failed","failure_category":"timeout","worktree_paths":{"/repo":"/wt"}`)
	if task := b.task(); task.Status != store.TaskStatusFailed || task.Landing != nil {
		t.Errorf("status %q, landing %+v, want another failure to stay one", task.Status, task.Landing)
	}
}
