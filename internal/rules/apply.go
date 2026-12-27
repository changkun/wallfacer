// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package rules

import (
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/look"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
)

// An Exception is a rule that does not count for a task, because a person has said so.
//
//ts:export RuleException
type Exception struct {
	Rule Rule `json:"rule"`
	// What says what the rule would have asked for, in words for the record.
	What   string `json:"what"`
	Reason string `json:"reason"`
}

// String is what the record says of it.
func (e Exception) String() string { return e.What + " (" + e.Reason + ")" }

// Allows reports whether a person can make an exception from a rule.
func (r Rules) Allows(rule Rule) bool {
	if r.Review == ByPerson && (rule == RuleReview || rule == RuleLand) {
		return false // they look at it on the host, where there is a button to merge all the same
	}
	return slices.Contains(excusable, rule) && !slices.Contains(r.Firm, rule)
}

// An Excuse is what a person says to do something that a rule is against.
//
//ts:export RuleExcuse
type Excuse struct {
	Rule   Rule   `json:"rule"`
	Reason string `json:"reason"`
}

var (
	// ErrFirm is returned for an excuse from a rule that has no exceptions.
	ErrFirm = errors.New("there is no exception from this rule")
	// ErrReason is returned for an excuse without a reason, or with one that is no line of a
	// commit message any more.
	ErrReason = errors.New("an exception needs a short reason")
)

const longestReason = 300

// ExceptionFor returns the exception that an excuse makes. It is the zero value when there
// is nothing to excuse, because the rule is gone or was never there.
func (r Rules) ExceptionFor(e Excuse) (Exception, error) {
	what, reason := r.unmet(e.Rule), strings.Join(strings.Fields(e.Reason), " ")
	switch {
	case what == "":
		return Exception{}, nil
	case !r.Allows(e.Rule):
		return Exception{}, ErrFirm
	case reason == "", utf8.RuneCountInString(reason) > longestReason:
		return Exception{}, ErrReason
	}
	return Exception{Rule: e.Rule, What: what, Reason: reason}, nil
}

// unmet says what is the case when a rule does not count, or nothing when it asks for
// nothing.
func (r Rules) unmet(rule Rule) string {
	switch {
	case rule == RuleLand && r.Land == ByPull:
		return "not by a pull request"
	case rule == RuleLand && r.Land == ByMerger:
		return "not by a pull request that somebody merges"
	case rule == RuleLand && r.Land == ByPush:
		return "not by a push"
	case rule == RuleReview && r.Review != "":
		return "not reviewed by agents"
	case rule == RuleTask && r.TaskCost > 0:
		return "cost more than " + harness.Dollars(r.TaskCost)
	case rule == RuleMonth && r.MonthCost > 0:
		return "went on after " + harness.Dollars(r.MonthCost) + " in the month"
	case rule == RuleRelease && r.OwnersRelease:
		return "not released by an owner"
	}
	return ""
}

// Without returns the rules that are left with some exceptions. One that is not allowed any
// more does not count.
func (r Rules) Without(exceptions []Exception) Rules {
	for _, e := range exceptions {
		if !r.Allows(e.Rule) {
			continue
		}
		switch e.Rule {
		case RuleLand:
			r.Land = ""
		case RuleReview:
			r.Review = ""
		case RuleTask:
			r.TaskCost = 0
		case RuleMonth:
			r.MonthCost = 0
		case RuleRelease:
			r.OwnersRelease = false
		}
	}
	return r
}

// Way returns how work for the main branch of a repository lands there, when a person has
// chosen a way. Work that stays on this computer is nobody else's matter.
func (r Rules) Way(chosen shipchoice.Land) shipchoice.Land {
	land := r.Land
	if land == "" && r.Review == ByPerson {
		land = ByPull // where else could they see it
	}
	switch {
	case chosen == shipchoice.LandHere:
		return chosen
	case land == ByPush:
		return shipchoice.LandPush
	case land == ByMerger, land == ByPull && !chosen.ByPull():
		return shipchoice.LandPull
	}
	return chosen
}

// Act is something that the automation does without a person.
type Act int

// The acts, each more than the one before.
const (
	Start  Act = iota + 1 // the work on a task, also again
	Judge                 // a test or a review, or bringing work up to date
	Accept                // work that is good enough
)

// May reports whether the automation may do something.
func (r Rules) May(act Act) bool {
	switch r.Alone {
	case AloneNothing:
		return false
	case AloneStart:
		return act <= Start
	case AloneJudge:
		return act <= Judge
	}
	return true
}

// Paths returns the files whose changes a person looks at, with those that the workspace has
// chosen.
func (r Rules) Paths(own look.Paths) look.Paths {
	if len(r.LookAt) == 0 {
		return own
	}
	return distinct(slices.Concat(own, r.LookAt))
}
