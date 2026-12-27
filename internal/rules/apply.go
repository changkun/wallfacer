// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package rules

import (
	"slices"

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
	if rule == RuleReview && r.Review == ByPerson {
		return false // on the host there is a button to merge all the same
	}
	return slices.Contains(excusable, rule) && !slices.Contains(r.Firm, rule)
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
