// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"net/http"
	"testing"

	"latere.ai/x/wallfacer/internal/adversarial/adversarialtest"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/store"
)

// TestSpending_WhatCounts is what agents do without a task as well: they review one, and
// write up a note. None of it counts in a workspace that the rules are not about.
func TestSpending_WhatCounts(t *testing.T) {
	t.Parallel()
	adversarialtest.NeedEngine(t)
	repo := atHost(t)
	a := newManagedAPI(t, repo)
	team := a.follows(t, repo)
	team.says(t, rules.Rules{})
	oneRoundReview(t, a, func(context.Context, string) (string, error) { return noAttacks, nil })
	spent := func(want float64) {
		t.Helper()
		if got := team.book.Spent(); got != want {
			t.Errorf("the month has %v, want %v", got, want)
		}
	}
	reviewed := func(branch string) {
		t.Helper()
		id := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, addWorktree(t, repo, branch))
		wantReply(t, a.post(id, "/review", ""), http.StatusAccepted, "running")
		a.settle(t)
	}
	reviewed("task/one")
	spent(0.5)
	a.writes(t)
	a.writeUp(t, a.note(t, map[string]any{"title": "Plan", "text": "Ship it."}).ID)
	spent(1)
	team.about = "github.com/acme/other"
	team.says(t, rules.Rules{})
	reviewed("task/another")
	a.writeUp(t, a.note(t, map[string]any{"title": "Another", "text": "Ship it."}).ID)
	spent(1)
}

// TestSpending_WhenTheMonthIsSpent stops what agents do: what the automation would start, and
// what a person asks for without a reason. A chat has no commit that could say one. Work
// that is there can land.
func TestSpending_WhenTheMonthIsSpent(t *testing.T) {
	t.Parallel()
	repo := atHost(t)
	a := newAPI(t, repo).follows(t, repo)
	a.says(t, rules.Rules{MonthCost: 5})
	backlog := a.seed(t, store.TaskStatusBacklog, "")
	untested := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, addWorktree(t, repo, "task/untested"))
	good := a.seedWith(t, store.TaskStatusWaiting, "sess-2", repo, addWorktree(t, repo, "task/good"))
	must(t, a.s.UpdateTaskTestRun(t.Context(), good, false, "pass"))
	must(t, a.book.Spend(5.5, 100, repo))
	a.switchOn(t, "autoimplement", "autotest", "autosubmit")
	if got := [3]store.TaskStatus{a.status(t, backlog), a.status(t, untested), a.status(t, good)}; got != [3]store.TaskStatus{store.TaskStatusBacklog, store.TaskStatusWaiting, store.TaskStatusCommitting} {
		t.Errorf("the tasks are %v", got)
	}

	message := a.do(http.MethodPost, "/agent/messages", `{"message":"hello"}`)
	wantRule(t, message, "rule_month", rules.RuleMonth)
	wantReply(t, message, http.StatusConflict, `"excusable":false`)
	rec := a.post(untested, "/resume", "")
	wantRule(t, rec, "rule_held", rules.RuleMonth)
	wantReply(t, rec, http.StatusConflict, "In Acme a member spends at most $5.00 in a month. You have spent $5.50.")
	wantReply(t, a.post(untested, "/resume", saying(t, rules.RuleMonth, "it is urgent")), http.StatusOK, "resumed")
	if got := a.task(t, untested).Exceptions; len(got) != 1 || got[0].String() != "went on after $5.00 in the month (it is urgent)" {
		t.Errorf("the task has %v", got)
	}
}

// TestSpending_NothingLandsUnseen that the person wants reviewed, although a review would
// spend too much. A test that has passed takes no place of it.
func TestSpending_NothingLandsUnseen(t *testing.T) {
	t.Parallel()
	adversarialtest.NeedEngine(t)
	repo := atHost(t)
	a := newAPI(t, repo).follows(t, repo)
	a.says(t, rules.Rules{MonthCost: 5})
	must(t, a.book.Spend(5, 100, repo))
	id := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, addWorktree(t, repo, "task/x"))
	must(t, a.s.UpdateTaskTestRun(t.Context(), id, false, "pass"))
	a.switchOn(t, "review", "autosubmit")
	if got := a.status(t, id); got != store.TaskStatusWaiting {
		t.Errorf("the task is %s", got)
	}
	wantReply(t, a.do(http.MethodPut, "/automation", `{"review":false,"autosubmit":true}`), http.StatusOK, "")
	a.settle(t)
	if got := a.status(t, id); got != store.TaskStatusCommitting {
		t.Errorf("without the switch the task is %s", got)
	}
}

// TestSpending_WorkThatIsMadeWaits in the backlog when the month is spent: a repair, and what
// takes other work back with an agent.
func TestSpending_WorkThatIsMadeWaits(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	team := f.follows(t, f.repo)
	bad := f.commit(t, "a.txt")
	f.checks[bad] = "FAILURE"
	f.failedCheck()
	landed := f.withCommit(t, "b.txt")
	team.says(t, rules.Rules{MonthCost: 5})
	must(t, team.book.Spend(5, 100, f.repo))
	if made := f.repair(t, http.StatusCreated); made.Works || f.status(t, made.Task.ID) != store.TaskStatusBacklog {
		t.Errorf("a repair starts: %+v", made)
	}
	f.r.TakenBack = f.undone("b.txt")
	if made := f.takeBack(t, landed, http.StatusCreated, ""); made.Status != store.TaskStatusBacklog {
		t.Errorf("the task that takes work back is %s", made.Status)
	}
	if calls := f.r.RunBackgroundCalls; len(calls) > 0 {
		t.Errorf("agents work on %v", calls)
	}
}
