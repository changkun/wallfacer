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
		"Your organization lets work get to this branch only by a pull request, so nothing was pushed.")
	failRuleReview = newFailure(http.StatusConflict, "rule_review",
		"In your organization agents look at work before it lands. Have it reviewed first.")
	failRulePerson = newFailure(http.StatusConflict, "rule_person",
		"In your organization another person looks at work before it lands. Nobody has approved this pull request yet.")
	failRuleRelease = newFailure(http.StatusConflict, "rule_release",
		"In your organization only owners make releases. Ask one of them.")
	failRuleHeld = newFailure(http.StatusConflict, "rule_held",
		"A rule of your organization keeps agents from working on this task.")
	failRuleMonth = newFailure(http.StatusConflict, "rule_month",
		"You have spent what a member of your organization may spend in a month, so no agent answers until the next one.")
	failRuleFirm = newFailure(http.StatusConflict, "rule_firm",
		"An owner of your organization allows no exception from this rule.")
	failRuleReason = newFailure(http.StatusUnprocessableEntity, "rule_reason",
		"Say in one or two short sentences why the rule does not count here. The commit has your reason.")
)

// against is the refusal of what a rule does not allow, with whose rule it is. With
// excusable, the same request goes through with an excuse for it.
func (h *Handler) against(f failure, rule rules.Rule, excusable bool) *refusal {
	return &refusal{failure: f, details: map[string]any{"rule": rule, "organization": h.rules.Given().Organization, "excusable": excusable}}
}

// except makes an exception for a task from each rule that a person has an excuse for, and
// returns the task as it is then. The caller holds promoteMu.
func (b *Board) except(ctx context.Context, task *store.Task, excuses []rules.Excuse) (*store.Task, *refusal) {
	under := b.ruleFor(task)
	for _, excuse := range excuses {
		exception, err := under.ExceptionFor(excuse)
		switch {
		case errors.Is(err, rules.ErrFirm):
			return nil, b.against(failRuleFirm, excuse.Rule, false)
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

// heldUp returns why no agent may work on a task, or nil when one may.
func (b *Board) heldUp(task *store.Task) *refusal {
	held := task.HeldBy(b.rules, b.Folders())
	if held == nil {
		return nil
	}
	refused := b.against(failRuleHeld, held.Rule, b.ruleFor(task).Allows(held.Rule))
	refused.details["why"] = held.Text
	return refused
}

// excuses are part of a request for something that a rule can be against.
type excuses struct {
	Anyway []rules.Excuse `json:"anyway"`
}

// goesOnAnyway makes the exceptions that a person has an excuse for, and returns the task or
// why no agent may work on it even so. The caller holds promoteMu.
func (b *Board) goesOnAnyway(ctx context.Context, task *store.Task, anyway []rules.Excuse) (*store.Task, *refusal) {
	task, refused := b.except(ctx, task, anyway)
	if refused == nil {
		refused = b.heldUp(task)
	}
	return task, refused
}

// isFree reports whether no rule keeps agents from working on a task.
func (b *Board) isFree(task *store.Task) bool { return task.HeldBy(b.rules, b.Folders()) == nil }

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

// may reports whether the rules let the automation of the workspace do something. It has no
// agent work once the person has spent what they may in a month.
func (b *Board) may(act rules.Act) bool {
	under := b.under()
	return under.May(act) && (act == rules.Accept || !b.rules.MonthIsSpent(under))
}

// spend books what agents have used for work in some folders with the organization whose
// rules hold there, if any.
func (h *Handler) spend(ctx context.Context, used store.TaskUsage, folders ...string) {
	if err := used.Spend(h.rules, folders...); err != nil {
		logger.Handler.WarnContext(ctx, "what an agent has used does not count for the month", "usd", used.CostUSD, "error", err)
	}
}

// chatsAreOver returns why no agent answers a chat of the workspace, or nil when one does. A
// chat has no work that could say why it went on, so there is no exception.
func (b *Board) chatsAreOver() *refusal {
	if !b.rules.MonthIsSpent(b.under()) {
		return nil
	}
	return b.against(failRuleMonth, rules.RuleMonth, false)
}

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
	// Spent is what the person has spent this month under the rules, in US dollars.
	Spent float64 `json:"spent"`
}

// boardRules returns nil when no rules hold for the workspace.
func (b *Board) boardRules() *boardRules {
	given := b.rules.Given()
	shown := boardRules{Organization: given.Organization, Owner: given.Owner, Rules: b.under(), Lands: map[string]shipchoice.Land{}, Idle: []string{}, Spent: b.rules.Spent()}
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
