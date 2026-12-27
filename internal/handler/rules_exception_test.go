// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/adversarial/adversarialtest"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
)

// saying is the body of a request with an excuse from a rule.
func saying(t *testing.T, rule rules.Rule, reason string) string {
	t.Helper()
	return toJSON(t, map[string]any{"anyway": []rules.Excuse{{Rule: rule, Reason: reason}}})
}

// hasCost has a task cost more than it did.
func (a *api) hasCost(t *testing.T, id uuid.UUID, usd float64) {
	t.Helper()
	must(t, a.s.AccumulateSubAgentUsage(t.Context(), id, store.SandboxActivityImplementation, store.TaskUsage{CostUSD: usd}))
}

// TestExceptions_ATaskGoesOn although it has cost too much, once its person says why. What
// they ask for is refused before.
func TestExceptions_ATaskGoesOn(t *testing.T) {
	t.Parallel()
	adversarialtest.NeedEngine(t)
	repo := atHost(t)
	a := newAPI(t, repo).follows(t, repo)
	a.says(t, rules.Rules{TaskCost: 1})
	oneRoundReview(t, a.api, func(context.Context, string) (string, error) { return noAttacks, nil })
	for _, path := range []string{"/resume", "/test", "/review"} {
		id := a.seedWith(t, store.TaskStatusInProgress, "sess-1", repo, addWorktree(t, repo, "task"+path))
		a.hasCost(t, id, 2)
		must(t, a.s.Hold(t.Context(), id, store.Held{Rule: rules.RuleTask, Text: "It has cost too much."}))
		rec := a.post(id, path, "")
		wantRule(t, rec, "rule_held", rules.RuleTask)
		wantReply(t, rec, http.StatusConflict, `"excusable":true`)
		wantReply(t, rec, http.StatusConflict, "In Acme a task costs at most $1.00. This one has cost $2.00.")
		wantReply(t, a.post(id, path, saying(t, rules.RuleTask, " \n")), http.StatusUnprocessableEntity, "rule_reason")
		if got := a.task(t, id); got.Status != store.TaskStatusWaiting || len(got.Exceptions) != 0 {
			t.Fatalf("after %s without a reason the task is %s with %v", path, got.Status, got.Exceptions)
		}
		if rec := a.post(id, path, saying(t, rules.RuleTask, "it is\nnearly done")); rec.Code >= 300 {
			t.Fatalf("%s with a reason: %d %s", path, rec.Code, rec.Body)
		}
		if got := a.task(t, id); got.Held != nil || path != "/review" && got.Status != store.TaskStatusInProgress {
			t.Errorf("after %s with a reason the task is %s, held by %+v", path, got.Status, got.Held)
		}
		if got, want := a.task(t, id).Exceptions, []rules.Exception{{Rule: rules.RuleTask, What: "cost more than $1.00", Reason: "it is nearly done"}}; !slices.Equal(got, want) {
			t.Errorf("%s has made %+v, want %+v", path, got, want)
		}
	}
}

// TestExceptions_ATaskStarts again from the backlog, once its person says why.
func TestExceptions_ATaskStarts(t *testing.T) {
	t.Parallel()
	repo := atHost(t)
	a := newAPI(t, repo).follows(t, repo)
	a.says(t, rules.Rules{TaskCost: 1})
	id := a.seed(t, store.TaskStatusBacklog, "")
	a.hasCost(t, id, 2)
	start := func(body string) string {
		return a.do(http.MethodPatch, "/tasks/"+id.String(), strings.Replace(body, "{", `{"status":"in_progress",`, 1)).Body.String()
	}
	if got := start(`{"timeout":5}`); !strings.Contains(got, "rule_held") || a.status(t, id) != store.TaskStatusBacklog {
		t.Errorf("a task starts that has cost too much: %s", got)
	}
	if got := start(saying(t, rules.RuleTask, "it is nearly done")); a.status(t, id) != store.TaskStatusInProgress {
		t.Errorf("a task does not start with a reason: %s", got)
	}
}

// TestExceptions_WhereThereAreNone refuses an excuse from a rule that an owner has made firm,
// and needs none from a rule that is gone.
func TestExceptions_WhereThereAreNone(t *testing.T) {
	t.Parallel()
	repo := atHost(t)
	a := newAPI(t, repo).follows(t, repo)
	id := a.seed(t, store.TaskStatusWaiting, "sess-1")
	a.hasCost(t, id, 2)
	a.says(t, rules.Rules{TaskCost: 1, Firm: []rules.Rule{rules.RuleTask}})
	wantReply(t, a.post(id, "/resume", ""), http.StatusConflict, `"excusable":false`)
	wantRule(t, a.post(id, "/resume", saying(t, rules.RuleTask, "it is nearly done")), "rule_firm", rules.RuleTask)
	a.says(t, rules.Rules{Review: rules.ByAgent})
	wantReply(t, a.post(id, "/resume", saying(t, rules.RuleTask, "it is nearly done")), http.StatusOK, "resumed")
	if got := a.task(t, id).Exceptions; len(got) != 0 {
		t.Errorf("there are exceptions from rules that are gone: %+v", got)
	}
}

// TestExceptions_WorkLands that no agent has looked at, and by the way that the workspace has
// chosen, when its person says why. The automation makes no exception.
func TestExceptions_WorkLands(t *testing.T) {
	t.Parallel()
	repo := atHost(t)
	a := newAPI(t, repo).follows(t, repo)
	a.says(t, rules.Rules{Land: rules.ByPull, Review: rules.ByAgent})
	id := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, addWorktree(t, repo, "task/x"))
	must(t, a.s.UpdateTaskTestRun(t.Context(), id, false, "pass"))
	a.switchOn(t, "autosubmit")

	rec := a.post(id, "/done", saying(t, rules.RuleLand, "the site is down"))
	wantRule(t, rec, "rule_review", rules.RuleReview)
	wantReply(t, rec, http.StatusConflict, `"excusable":true`)
	wantReply(t, a.post(id, "/done", saying(t, rules.RuleReview, "one word")), http.StatusOK, "ok")
	want := []rules.Exception{
		{Rule: rules.RuleLand, What: "not by a pull request", Reason: "the site is down"},
		{Rule: rules.RuleReview, What: "not reviewed by agents", Reason: "one word"},
	}
	if got := a.task(t, id); got.Status != store.TaskStatusCommitting || !slices.Equal(got.Exceptions, want) {
		t.Errorf("the task is %s with %+v, want %+v", got.Status, got.Exceptions, want)
	}
}

// TestExceptions_NoneByTheAutomation leaves a task alone that has cost too much, whatever is
// switched on.
func TestExceptions_NoneByTheAutomation(t *testing.T) {
	t.Parallel()
	adversarialtest.NeedEngine(t)
	repo := atHost(t)
	a := newAPI(t, repo).follows(t, repo)
	a.says(t, rules.Rules{TaskCost: 1})
	reviewed := false
	oneRoundReview(t, a.api, func(context.Context, string) (string, error) { reviewed = true; return noAttacks, nil })
	untested := a.seedWith(t, store.TaskStatusWaiting, "", repo, addWorktree(t, repo, "task/untested"))
	unseen := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, addWorktree(t, repo, "task/unseen"))
	failed := a.seedWith(t, store.TaskStatusWaiting, "sess-2", repo, addWorktree(t, repo, "task/failed"))
	must(t, a.s.UpdateTaskTestRun(t.Context(), failed, true, ""))
	must(t, a.s.ForceUpdateTaskStatus(t.Context(), failed, store.TaskStatusInProgress))
	_, err := a.s.EndTest(t.Context(), failed, "fail", "It does not build.")
	must(t, err)
	backlog := a.seed(t, store.TaskStatusBacklog, "")
	want := map[uuid.UUID]store.TaskStatus{untested: store.TaskStatusWaiting, unseen: store.TaskStatusWaiting, failed: store.TaskStatusWaiting, backlog: store.TaskStatusBacklog}
	for id := range want {
		a.hasCost(t, id, 2)
	}
	a.switchOn(t, "autoimplement", "autotest")
	a.switchOn(t, "review")
	for id, status := range want {
		if got := a.task(t, id); got.Status != status || len(got.Exceptions) != 0 {
			t.Errorf("%q is %s with %v, want %s", got.Prompt, got.Status, got.Exceptions, status)
		}
	}
	if n := a.r.started(); n != 0 || reviewed {
		t.Errorf("%d agents have started, and there was a review: %v", n, reviewed)
	}
}

// TestExceptions_ARelease by somebody who is no owner has the reason in its tag. A command
// writes the tag itself, so there is none then.
func TestExceptions_ARelease(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	team := f.follows(t, f.repo)
	head := git(t, f.repo, "rev-parse", "HEAD")
	release := func(reason string) (code int, body string) {
		rec := f.do(http.MethodPost, "/shipping/release", toJSON(t, shipping.ReleaseRequest{Folder: f.repo, Commit: head, Version: "v1.0.0", Notes: "All of it.\n", Reason: reason}))
		return rec.Code, rec.Body.String()
	}
	refused := func(says shipping.OwnersOnly, reason, excusable string) {
		t.Helper()
		if got := f.page(t).Repositories[0].ByOwners; got != says {
			t.Errorf("the page says %q, want %q", got, says)
		}
		if code, body := release(reason); code != http.StatusConflict || !strings.Contains(body, `"excusable":`+excusable) {
			t.Errorf("a release with the reason %q: %d %s", reason, code, body)
		}
	}
	team.says(t, rules.Rules{OwnersRelease: true, Firm: []rules.Rule{rules.RuleRelease}})
	refused(shipping.Never, "no owner answers", "false")
	team.says(t, rules.Rules{OwnersRelease: true})
	f.choose(t, shipchoice.Shipping{Land: shipchoice.LandPush, Release: shipchoice.ReleaseTag, Command: "git tag {version}"})
	refused(shipping.Never, "no owner answers", "false")
	f.choose(t, byTag)
	refused(shipping.WithReason, "", "true")
	if code, body := release(strings.Repeat("long ", 100)); code != http.StatusUnprocessableEntity || !strings.Contains(body, "rule_reason") {
		t.Errorf("a long reason: %d %s", code, body)
	}
	if code, body := release("no owner\nanswers"); code != http.StatusOK {
		t.Fatalf("a release with a reason: %d %s", code, body)
	}
	const want = "All of it.\n\nException: not released by an owner (no owner answers)"
	if got := git(t, f.origin, "tag", "--list", "--format=%(contents)", "v1.0.0"); got != want {
		t.Errorf("the tag says %q, want %q", got, want)
	}
}
