// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
)

var byItself = shipchoice.Shipping{Land: shipchoice.LandPullAuto, Release: shipchoice.ReleaseNone}

// look has the server look at GitHub once, as it does every two minutes.
func (f *shippingFixture) look(t *testing.T) {
	t.Helper()
	f.connect("me") // forgets what GitHub said before
	f.switchOn(t, "repair")
}

// inPulls puts accepted tasks on the board, each in a pull request of its own.
func (f *shippingFixture) inPulls(t *testing.T, n int) []uuid.UUID {
	t.Helper()
	var ids []uuid.UUID
	for i := range n {
		branch, pull, head := fmt.Sprintf("task/%d", i), fmt.Sprintf("PR_%d", i), fmt.Sprintf("h%d", i)
		id := f.seedWith(t, store.TaskStatusWaiting, "sess-1", f.repo, addWorktree(t, f.repo, branch))
		f.pulls = append(f.pulls, map[string]any{"id": pull, "number": i + 1, "state": "OPEN", "headRefName": branch, "headRefOid": head})
		must(t, f.s.Accept(t.Context(), id, store.Acceptance{By: store.TriggerUser}))
		must(t, f.s.SetPull(t.Context(), id, f.repo, store.PullRef{ID: pull, Number: i + 1, Head: head}))
		must(t, f.s.WaitForHost(t.Context(), id))
		ids = append(ids, id)
	}
	return ids
}

func (f *shippingFixture) letMerge() {
	f.answers = map[string]any{
		"node":             data("node", map[string]any{"repository": map[string]any{"squashMergeAllowed": true}}),
		"mergePullRequest": data("mergePullRequest", map[string]any{}),
	}
}

func (f *shippingFixture) wantMerges(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(f.merges, want) {
		t.Errorf("GitHub was asked to merge %q, want %q", f.merges, want)
	}
}

func TestMergesItself_OnceForEachCommit(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byItself)
	id := f.inPull(t, true)
	f.letMerge()
	f.look(t)
	f.wantMerges(t) // GitHub does not say that it can be merged

	f.pulls[0]["mergeStateStatus"] = "CLEAN"
	f.answers["mergePullRequest"] = map[string]any{"errors": []map[string]any{{"type": "UNPROCESSABLE", "message": "Try again."}}}
	f.look(t)
	f.letMerge()
	f.look(t)
	f.look(t) // it was thrown out of a queue, or is not merged for another reason
	f.wantMerges(t, "mergePullRequest PR_8 h8", "mergePullRequest PR_8 h8")

	f.pulls[0]["headRefOid"] = "h9" // somebody has pushed to it, and no landing did
	f.look(t)
	f.wantMerges(t, "mergePullRequest PR_8 h8", "mergePullRequest PR_8 h8")

	must(t, f.s.Accept(t.Context(), id, store.Acceptance{By: store.TriggerUser}))
	must(t, f.s.SetPull(t.Context(), id, f.repo, store.PullRef{ID: "PR_8", Number: 8, Head: "h9"}))
	must(t, f.s.WaitForHost(t.Context(), id))
	f.look(t)
	f.wantMerges(t, "mergePullRequest PR_8 h8", "mergePullRequest PR_8 h8", "mergePullRequest PR_8 h9")
}

func TestMergesItself_OnlyWhatWasAcceptedForIt(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		choice   shipchoice.Shipping
		accepted bool
		stopped  bool
	}{
		"a person merges":         {choice: byPull, accepted: true},
		"nobody has accepted it":  {choice: byItself},
		"its landing has stopped": {choice: byItself, accepted: true, stopped: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newShippingFixture(t, c.choice)
			id := f.inPull(t, c.accepted)
			if c.stopped {
				must(t, f.s.HostHasDecided(t.Context(), id, "closed"))
				must(t, f.s.StopLanding(t.Context(), id, store.LandingStop{Problem: store.ProblemClosed, Text: "It was closed."}))
			}
			f.pulls[0]["mergeStateStatus"] = "CLEAN"
			f.letMerge()
			f.look(t)
			f.wantMerges(t)
		})
	}
}

// Every merge puts the others behind again, so they are brought up to date one
// after the other, in the order in which they were accepted.
func TestMergesItself_OneIsBroughtUpToDateAtATime(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byItself)
	ids := f.inPulls(t, 3)
	for _, p := range f.pulls {
		p["mergeStateStatus"] = "BEHIND"
	}
	f.look(t)
	if got := f.r.Landing(); !slices.Equal(got, ids[:1]) {
		t.Fatalf("%v land, want the first of %v", got, ids)
	}
	must(t, f.s.WaitForHost(t.Context(), ids[0]))
	f.pulls[0]["mergeStateStatus"], f.pulls[0]["statusCheckRollup"] = "BLOCKED", map[string]any{"contexts": map[string]any{
		"checkRunCountsByState": []map[string]any{{"state": "IN_PROGRESS", "count": 1}},
	}}
	f.look(t)
	if got := f.r.Landing(); len(got) != 1 {
		t.Errorf("%v land while the checks of the first run", got)
	}
}

// The board of a team can change what a task asks for while its work is in a pull request.
func TestMergesItself_NotWhatIsNoLongerChecked(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		by     store.Trigger
		merged []string
	}{
		"automation has accepted it": {by: store.TriggerAutoSubmit},
		"a person has accepted it":   {by: store.TriggerUser, merged: []string{"mergePullRequest PR_8 h8"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newShippingFixture(t, byItself)
			id := f.inPull(t, false)
			f.acceptedBy(t, id, c.by)
			must(t, f.s.TakeText(t.Context(), id, store.SharedText{Prompt: "add a parser", Criteria: "It is fast"}, store.Shared{Board: "b", ID: "1"}))
			f.pulls[0]["mergeStateStatus"] = "CLEAN"
			f.letMerge()
			f.look(t)
			f.wantMerges(t, c.merged...)
		})
	}
}

// Its person has pressed "Sync" while GitHub was asked, and the landing met a conflict.
func TestMergesItself_NotWhatHasStoppedMeanwhile(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byItself)
	id := f.inPull(t, true)
	f.pulls[0]["mergeStateStatus"] = "BEHIND"
	f.onAsked = func() {
		must(t, f.s.Accept(t.Context(), id, store.Acceptance{By: store.TriggerUser}))
		must(t, f.s.StopLanding(t.Context(), id, store.LandingStop{Problem: store.ProblemConflict, Text: "There is a conflict."}))
	}
	f.look(t)
	if f.lands(id) {
		t.Error("the work goes through the line again")
	}
}

// Somebody who presses "Merge when ready" expects that it is merged, also where the
// workspace leaves the merge to a person.
func TestMergesItself_WhatSomebodyAskedFor(t *testing.T) {
	t.Parallel()
	for name, asked := range map[string]bool{"when ready": true, "not asked": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newShippingFixture(t, byPull)
			id := f.inPull(t, true)
			f.pulls[0]["mergeStateStatus"] = "BEHIND"
			if asked {
				f.pulls[0]["autoMergeRequest"] = map[string]any{"enabledAt": "2026-12-25T10:00:00Z"}
			}
			f.look(t)
			if f.lands(id) != asked {
				t.Errorf("the task goes through the line: %v, want %v", f.lands(id), asked)
			}
			f.wantMerges(t)
		})
	}
}
