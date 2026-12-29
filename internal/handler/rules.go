// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failRuleLand = newFailure(http.StatusConflict, "rule_land",
		"Your organization requires a pull request for this branch. Nothing was pushed.")
	failRuleReview = newFailure(http.StatusConflict, "rule_review",
		"Your organization requires a review by an agent before a merge. Start a review first.")
	failRulePerson = newFailure(http.StatusConflict, "rule_person",
		"Your organization requires approval by another person. This pull request is not approved yet.")
	failRuleRelease = newFailure(http.StatusConflict, "rule_release",
		"Your organization allows only owners to release.")
	failRuleAlone = newFailure(http.StatusConflict, "rule_alone",
		"Your organization does not allow automatic starts, so agents ask first.")
	failRuleFirm = newFailure(http.StatusConflict, "rule_firm",
		"Your organization allows no exceptions to this rule.")
	failRuleReason = newFailure(http.StatusUnprocessableEntity, "rule_reason",
		"Enter a short reason. It is recorded in the commit.")
)

// against is the refusal of what a rule about some folders does not allow, with whose rule it
// is. With excusable, the same request goes through with an excuse for it.
func (h *Handler) against(f failure, rule rules.Rule, excusable bool, folders ...string) *refusal {
	return &refusal{failure: f, details: map[string]any{"rule": rule, "organization": h.rules.From(folders...).Organization, "excusable": excusable}}
}

// except makes an exception for a task from each rule that a person has an excuse for, and
// returns the task as it is then.
func (b *Board) except(ctx context.Context, task *store.Task, excuses []rules.Excuse) (*store.Task, *refusal) {
	under := b.ruleFor(task)
	for _, excuse := range excuses {
		exception, err := under.ExceptionFor(excuse)
		switch {
		case errors.Is(err, rules.ErrFirm):
			return nil, b.against(failRuleFirm, excuse.Rule, false, task.Folders(b.Folders())...)
		case err != nil:
			return nil, &refusal{failure: failRuleReason, cause: err}
		case exception.Rule == "":
			continue
		}
		if err := b.store.AddException(ctx, task.ID, exception); err != nil {
			return nil, &refusal{failure: failTaskNotSaved, cause: err}
		}
	}
	if len(excuses) == 0 {
		return task, nil
	}
	task, err := b.store.GetTask(ctx, task.ID)
	if err != nil {
		return nil, &refusal{failure: failTaskNotFound}
	}
	return task, nil
}

// ruleFor returns the rules about a task without its exceptions.
func (b *Board) ruleFor(task *store.Task) rules.Rules {
	return b.rules.Of(task.Folders(b.Folders())...)
}

// SetRules has the rules of the organizations that this computer has joined hold. The runner
// has the same book.
func (h *Handler) SetRules(book *rules.Book) { h.rules = book }

// RulesChanged tells the consoles and what works by itself that there are other rules.
func (h *Handler) RulesChanged() { h.boards.changed.Publish(struct{}{}) }

// under returns the rules that hold for the workspace.
func (b *Board) under() rules.Rules { return b.rules.Of(b.Folders()...) }

// may reports whether the rules let the automation of the workspace do something.
func (b *Board) may(act rules.Act) bool { return b.under().May(act) }

// spend books what agents have used for work in some folders with the organization whose
// rules hold there, if any.
func (h *Handler) spend(ctx context.Context, used store.TaskUsage, folders ...string) {
	if err := used.Spend(h.rules, folders...); err != nil {
		logger.Handler.WarnContext(ctx, "what an agent has used does not count for the month", "usd", used.CostUSD, "error", err)
	}
}

// lands returns how the work of a task lands in a folder.
func (b *Board) lands(ctx context.Context, t *store.Task, folder string) shipchoice.Land {
	return runner.LandsBy(ctx, b.rules, b.record(), t, folder)
}

// landsFromHere returns how the branch that a folder has checked out gets to others when a
// person has chosen a way.
func (b *Board) landsFromHere(ctx context.Context, folder string, chosen shipchoice.Land) shipchoice.Land {
	return b.rules.Way(folder, chosen, nil, func() bool { return gitbranch.IsMain(ctx, folder, shipping.BranchOf(ctx, folder)) })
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
	given := b.rules.From(b.Folders()...)
	shown := boardRules{Organization: given.Organization, Owner: given.Owner, Rules: given.Rules, Lands: map[string]shipchoice.Land{}, Idle: []string{}}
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
		if !b.lets(automation) || automation == "release" && !b.mayReleaseAlone() {
			shown.Idle = append(shown.Idle, automation)
		}
	}
	slices.Sort(shown.Idle)
	return &shown
}
