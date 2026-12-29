// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
)

var byPull = shipchoice.Shipping{Land: shipchoice.LandPull, Release: shipchoice.ReleaseNone}

// inPull puts a waiting task on the board whose work is in the pull request PR_8,
// opened by hand, or by a landing after the work was accepted.
func (f *shippingFixture) inPull(t *testing.T, accepted bool) uuid.UUID {
	t.Helper()
	id := f.seedWith(t, store.TaskStatusWaiting, "sess-1", f.repo, addWorktree(t, f.repo, "task/x"))
	f.pulls = []map[string]any{{"id": "PR_8", "number": 8, "state": "OPEN", "headRefName": "task/x", "headRefOid": "h8"}}
	must(t, f.s.SetPull(t.Context(), id, f.repo, store.PullRef{ID: "PR_8", Number: 8}))
	if accepted {
		f.accepted(t, id)
	}
	return id
}

// accepted has a landing push the work of a task to the pull request.
func (f *shippingFixture) accepted(t *testing.T, id uuid.UUID) {
	t.Helper()
	f.acceptedBy(t, id, store.TriggerUser)
}

func (f *shippingFixture) acceptedBy(t *testing.T, id uuid.UUID, by store.Trigger) {
	t.Helper()
	must(t, f.s.Accept(t.Context(), id, store.Acceptance{By: by}))
	must(t, f.s.SetPull(t.Context(), id, f.repo, store.PullRef{ID: "PR_8", Number: 8, Head: "h8"}))
	must(t, f.s.WaitForHost(t.Context(), id))
}

// become has GitHub say this about the pull request from now on.
func (f *shippingFixture) become(name string, value any) {
	f.pulls[0][name] = value
	f.connect("me") // forgets what GitHub said before
}

func (f *shippingFixture) lands(id uuid.UUID) bool { return slices.Contains(f.r.Landing(), id) }

func TestPulls_ATaskLandsWhenItsPullRequestHasEnded(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		byHand bool
		state  string
		first  func(f *shippingFixture, id uuid.UUID) error // before GitHub says so
		lands  bool
	}{
		"accepted and merged":       {state: "MERGED", lands: true},
		"accepted and closed":       {state: "CLOSED", lands: true},
		"accepted and open":         {state: "OPEN"},
		"opened by hand and merged": {byHand: true, state: "MERGED", lands: true},
		"opened by hand and closed": {byHand: true, state: "CLOSED"},
		"merged after the agent fails": {byHand: true, state: "MERGED", lands: true, first: func(f *shippingFixture, id uuid.UUID) error {
			return f.s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusFailed)
		}},
		"merged while the agent works": {state: "MERGED", first: func(f *shippingFixture, id uuid.UUID) error {
			return f.s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusInProgress)
		}},
		"merged, and one of two repositories has it": {state: "MERGED", first: func(f *shippingFixture, id uuid.UUID) error {
			return f.s.SetPull(t.Context(), id, f.repo, store.PullRef{ID: "PR_8", Number: 8, Head: "h8", Merged: "c8"})
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newShippingFixture(t, byPull)
			id := f.inPull(t, !c.byHand)
			if c.first != nil {
				must(t, c.first(f, id))
			}
			before := f.status(t, id)
			f.become("state", c.state)
			f.page(t)
			if f.lands(id) != c.lands {
				t.Errorf("the task lands: %v, want %v", f.lands(id), c.lands)
			}
			if got := f.status(t, id); !c.lands && got != before {
				t.Errorf("the task is %s, was %s", got, before)
			}
		})
	}
}

// A landing can end before it hears of the merge, for example because the commit
// of what is left in the worktree fails. The person decides then, and the task is
// not sent into the line again with every look at the page.
func TestPulls_AMergeBringsATaskBackOnce(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byPull)
	id := f.inPull(t, false)
	f.become("state", "MERGED")
	for range 2 {
		f.page(t)
		if err := f.s.StopLanding(t.Context(), id, store.LandingStop{Problem: store.ProblemCommit, Text: "a hook fails"}); err != nil && f.status(t, id) != store.TaskStatusWaiting {
			t.Fatal(err)
		}
	}
	if got := f.r.Landing(); len(got) != 1 {
		t.Errorf("the task was sent into the line %d times", len(got))
	}
}

// Whoever looks finds out: the page of the task, and the server by itself, also
// when no switch is on.
func TestPulls_WhoFindsOut(t *testing.T) {
	t.Parallel()
	for name, look := range map[string]func(*testing.T, *shippingFixture, uuid.UUID){
		"the task": func(t *testing.T, f *shippingFixture, id uuid.UUID) { f.ways(t, id) },
		"nobody": func(t *testing.T, f *shippingFixture, id uuid.UUID) {
			ctx, cancel := context.WithCancel(t.Context())
			t.Cleanup(cancel)
			f.h.StartAutomation(ctx)
			waittest.For(t, waitLimit, func() bool { return f.lands(id) })
			cancel()
			f.settle(t)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newShippingFixture(t, byPull)
			id := f.inPull(t, true)
			f.become("state", "MERGED")
			look(t, f, id)
			if !f.lands(id) {
				t.Error("the task does not land")
			}
		})
	}
}

// When an agent could not be told something, no other is told by itself. Pull
// requests are followed all the same, and GitHub, which limits how much it is
// asked, is left alone when there are none.
func TestPulls_AreFollowedWhileNobodyIsTold(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byPull)
	id := f.inPull(t, true)
	f.become("statusCheckRollup", map[string]any{"contexts": map[string]any{"checkRunCountsByState": []map[string]any{{"state": "FAILURE", "count": 1}}}})
	f.failedCheckWith(reply(http.StatusInternalServerError, ""))
	f.switchOn(t, "repair")
	if _, paused := f.pausedFor(t, "host"); !paused {
		t.Fatal("the watcher is not paused")
	}
	f.become("state", "MERGED")
	f.switchOn(t, "repair")
	if !f.lands(id) {
		t.Error("the task does not land")
	}

	must(t, f.s.Landed(t.Context(), id))
	f.connect("me")
	asked := f.asked
	f.switchOn(t, "repair")
	if f.asked != asked {
		t.Error("GitHub was asked although no work is there")
	}
}

// Nothing that runs by itself changes work that is in a pull request, though each
// of these would without one.
func TestPulls_AutomationLeavesTheirWorkAlone(t *testing.T) {
	t.Parallel()
	for toggle, first := range map[string]func(*testing.T, *shippingFixture, uuid.UUID){
		"autosync":      func(t *testing.T, f *shippingFixture, _ uuid.UUID) { f.commit(t, "new.txt") },
		"autoimplement": func(t *testing.T, f *shippingFixture, id uuid.UUID) { f.failTests(t, id, "signs are not read", 1) },
		"autotest":      func(*testing.T, *shippingFixture, uuid.UUID) {},
		"review":        func(*testing.T, *shippingFixture, uuid.UUID) {},
	} {
		for _, accepted := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, accepted %v", toggle, accepted), func(t *testing.T) {
				t.Parallel()
				f := newShippingFixture(t, byPull)
				id := f.inPull(t, false)
				first(t, f, id)
				if accepted {
					f.accepted(t, id)
				}
				before := f.taskNow(t, id)
				f.switchOn(t, toggle)
				task := f.taskNow(t, id)
				changed := task.Status != before.Status || task.ReviewOutcome != before.ReviewOutcome || f.r.wasSynced(id) || f.r.started() != 0
				if changed == accepted {
					t.Errorf("the task is %s, reviewed %q, synced %v, with %d runs", task.Status, task.ReviewOutcome, f.r.wasSynced(id), f.r.started())
				}
			})
		}
	}
}

// "Sync" brings what is new on main into the pull request, which a landing does.
func TestPulls_SyncGoesThroughTheLine(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byPull)
	id := f.inPull(t, true)
	wantReply(t, f.post(id, "/sync", ""), http.StatusOK, "syncing")
	if task := f.taskNow(t, id); !f.lands(id) || f.r.wasSynced(id) || task.Status != store.TaskStatusCommitting || task.Landing.OnHost {
		t.Errorf("the task is %s with %+v, synced %v", task.Status, task.Landing, f.r.wasSynced(id))
	}
	// The person has not accepted the work again when the landing has stopped.
	must(t, f.s.WaitForHost(t.Context(), id))
	must(t, f.s.HostHasDecided(t.Context(), id, "closed"))
	must(t, f.s.StopLanding(t.Context(), id, store.LandingStop{Problem: store.ProblemClosed, Text: "It was closed."}))
	wantReply(t, f.post(id, "/sync", ""), http.StatusOK, "syncing")
	if !f.r.wasSynced(id) || len(f.r.Landing()) != 1 {
		t.Errorf("synced %v, %d landings", f.r.wasSynced(id), len(f.r.Landing()))
	}
}
