// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"slices"

	"latere.ai/x/pkg/statemachine"
)

// StatusMachine is the spec lifecycle state machine.
//
// The completion gate: validated → complete is not a legal edge. A spec
// reaches complete only through testing, where the drift pipeline renders a
// verdict. validated → stale stays legal because stale propagation
// (SpreadStale) marks validated dependents stale when an upstream changes.
var StatusMachine = statemachine.Must(statemachine.New("Spec", []Status{StatusVague, StatusDrafted}, map[Status][]Status{
	StatusVague:     {StatusDrafted, StatusArchived},
	StatusDrafted:   {StatusValidated, StatusStale, StatusArchived},
	StatusValidated: {StatusTesting, StatusStale, StatusArchived},
	StatusTesting:   {StatusComplete, StatusStale, StatusArchived},
	StatusComplete:  {StatusStale, StatusArchived},
	StatusStale:     {StatusDrafted, StatusValidated, StatusArchived},
	StatusArchived:  {StatusDrafted},
}))

// NextStatuses returns the statuses that a spec can have after the given one, in the order of
// [ValidStatuses].
func NextStatuses(from Status) []Status {
	return slices.DeleteFunc(ValidStatuses(), func(to Status) bool { return !StatusMachine.Can(from, to) })
}

// ValidStatuses returns all valid spec status values, in the order in which a spec has them.
func ValidStatuses() []Status {
	return []Status{
		StatusVague, StatusDrafted, StatusValidated, StatusTesting,
		StatusComplete, StatusStale, StatusArchived,
	}
}

// ValidEfforts returns all valid spec effort values.
func ValidEfforts() []Effort {
	return []Effort{EffortSmall, EffortMedium, EffortLarge, EffortXLarge}
}
