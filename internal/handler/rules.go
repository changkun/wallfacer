// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"net/http"
	"slices"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failRuleLand = newFailure(http.StatusConflict, "rule_land",
		"Your organization lets work get to this branch only by a pull request, so nothing was pushed.")
	failRuleReview = newFailure(http.StatusConflict, "rule_review",
		"In your organization agents look at work before it lands. Have it reviewed first.")
	failRulePerson = newFailure(http.StatusConflict, "rule_person",
		"In your organization another person looks at work before it lands. Nobody has approved this pull request yet.")
	failRuleRelease = newFailure(http.StatusConflict, "rule_release",
		"In your organization only owners make releases. Ask one of them.")
	failRuleHeld = newFailure(http.StatusConflict, "rule_held",
		"A rule of your organization keeps agents from working on this task.")
)

// failRule answers what a rule does not allow, with whose rule it is.
func (h *Handler) failRule(w http.ResponseWriter, r *http.Request, f failure, rule rules.Rule) {
	failWith(w, r, f, nil, map[string]any{"rule": rule, "organization": h.rules.Given().Organization})
}

// SetRules has the rules of the organization that this computer has joined hold. The runner
// has the same book.
func (h *Handler) SetRules(book *rules.Book) { h.rules = book }

// RulesChanged has the tasks go on that no rule holds any more, and tells the consoles and
// what works by itself.
func (h *Handler) RulesChanged(ctx context.Context) {
	h.runner.RulesChanged(ctx)
	h.boards.changed.Publish(struct{}{})
}

// under returns the rules that hold for the workspace.
func (b *Board) under() rules.Rules { return b.rules.Of(b.Folders()...) }

// may reports whether the rules let the automation of the workspace do something.
func (b *Board) may(act rules.Act) bool { return b.under().May(act) }

// lands returns how the work of a task lands in a folder.
func (b *Board) lands(ctx context.Context, t *store.Task, folder string) shipchoice.Land {
	return runner.LandsBy(ctx, b.rules, b.record(), t, folder)
}

// landsFromHere returns how the branch that a folder has checked out gets to others when a
// person has chosen a way.
func (b *Board) landsFromHere(ctx context.Context, folder string, chosen shipchoice.Land) shipchoice.Land {
	return b.rules.Way(folder, gitbranch.Upstream(ctx, folder, shipping.BranchOf(folder)), chosen, nil)
}

// lacksReview reports whether agents have to look at the work of a task before it lands.
func (b *Board) lacksReview(t *store.Task, byPerson bool) bool {
	return t.LacksReview(t.Under(b.rules, b.Folders()), byPerson)
}

// mayMerge returns the failure when a rule does not let a pull request be merged yet, and
// which rule that is. The task is nil for a pull request that comes from none.
func (b *Board) mayMerge(folder string, t *store.Task, pull github.Pull, byPerson bool) (failure, rules.Rule) {
	switch {
	case b.rules.Of(folder).Review == rules.ByPerson && pull.Review != github.ReviewApproved:
		return failRulePerson, rules.RuleReview
	case t != nil && b.lacksReview(t, byPerson):
		return failRuleReview, rules.RuleReview
	}
	return failure{}, ""
}

// boardRules are the rules that hold for a workspace.
//
//ts:export BoardRules
type boardRules struct {
	Organization string      `json:"organization"`
	Owner        bool        `json:"owner"` // whether the person of this computer is one
	Rules        rules.Rules `json:"rules"`
	// Lands has the folders in which work for the main branch lands otherwise than the
	// workspace has chosen.
	Lands map[string]shipchoice.Land `json:"lands"`
	// Idle has the switches of the automation that do nothing, also when they are on.
	Idle []string `json:"idle"`
}

// boardRules returns nil when no rules hold for the workspace.
func (b *Board) boardRules() *boardRules {
	given := b.rules.Given()
	shown := boardRules{Organization: given.Organization, Owner: given.Owner, Rules: b.under(), Lands: map[string]shipchoice.Land{}, Idle: []string{}}
	if len(shown.Rules.Repositories) == 0 {
		return nil
	}
	ws := b.record()
	for _, folder := range b.Folders() {
		chosen := ws.ShippingFor(folder).Land
		if way := b.rules.Of(folder).Way(chosen); way != chosen {
			shown.Lands[folder] = way
		}
	}
	for automation := range actOf {
		if !b.lets(automation) {
			shown.Idle = append(shown.Idle, automation)
		}
	}
	slices.Sort(shown.Idle)
	return &shown
}
