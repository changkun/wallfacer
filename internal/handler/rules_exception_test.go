// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// saying is the body of a request with an excuse from a rule.
func saying(t *testing.T, rule rules.Rule, reason string) string {
	t.Helper()
	return toJSON(t, map[string]any{"anyway": []rules.Excuse{{Rule: rule, Reason: reason}}})
}

// TestExceptions_WhereThereAreNone refuses an excuse from a rule that an owner has made firm,
// and one without a reason. A rule that is gone needs none.
func TestExceptions_WhereThereAreNone(t *testing.T) {
	t.Parallel()
	repo := atHost(t)
	a := newAPI(t, repo).follows(t, repo)
	id := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, addWorktree(t, repo, "task/x"))
	a.says(t, rules.Rules{Review: rules.ByAgent, Firm: []rules.Rule{rules.RuleReview}})
	a.reviewed(t, id, hooks.Impossible)
	wantReply(t, a.post(id, "/done", ""), http.StatusConflict, `"excusable":false`)
	wantRule(t, a.post(id, "/done", saying(t, rules.RuleReview, "one word")), "rule_firm", rules.RuleReview)
	a.says(t, rules.Rules{Review: rules.ByAgent})
	wantReply(t, a.post(id, "/done", saying(t, rules.RuleReview, " \n")), http.StatusUnprocessableEntity, "rule_reason")
	a.says(t, rules.Rules{Recorded: true})
	wantReply(t, a.post(id, "/done", saying(t, rules.RuleReview, "one word")), http.StatusOK, "ok")
	if got := a.task(t, id).Exceptions; len(got) != 0 {
		t.Errorf("there are exceptions from rules that are gone: %+v", got)
	}
}

// TestExceptions_WorkLands that no agent could look at, and by the way that the workspace has
// chosen, when its person says why. The automation makes no exception.
func TestExceptions_WorkLands(t *testing.T) {
	t.Parallel()
	repo := atHost(t)
	a := newAPI(t, repo).follows(t, repo)
	a.says(t, rules.Rules{Land: rules.ByPull, Review: rules.ByAgent})
	id := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, addWorktree(t, repo, "task/x"))
	a.reviewed(t, id, hooks.Impossible)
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

// TestExceptions_ARelease by somebody who is no owner has the reason in its tag. A command
// writes the tag itself, so there is none then.
func TestExceptions_ARelease(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	team := f.follows(t, f.repo)
	head := testrepo.Tip(t, f.repo, "HEAD")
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
