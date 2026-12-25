// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package calendar

import (
	"cmp"
	"slices"
	"time"
)

// An Action is something that can happen at an event.
type Action string

// Remind tells the person that the event begins.
const Remind Action = "remind"

// A Step is one thing that should happen for one event.
type Step struct {
	Action Action
	Event  Event
	Plan   Plan
	At     time.Time
	Until  time.Time // after that it is of no use any more
}

// steps returns what p has happen at e.
func (p Plan) steps(e Event) []Step {
	var steps []Step
	if p.Remind != nil {
		until := e.Start.Add(5 * time.Minute)
		if e.AllDay {
			until = e.End
		}
		steps = append(steps, Step{Action: Remind, Event: e, Plan: p, At: e.Start.Add(-time.Duration(*p.Remind) * time.Minute), Until: until})
	}
	return steps
}

// did is a step that was taken. The start is part of it, so that an event that was
// moved is planned anew.
type did struct {
	Action   Action    `json:"action"`
	Calendar string    `json:"calendar"`
	UID      string    `json:"uid"`
	Start    time.Time `json:"start"`
}

func (s Step) did() did {
	return did{Action: s.Action, Calendar: s.Event.Calendar, UID: s.Event.UID, Start: s.Event.Start}
}

func (d did) equal(other did) bool {
	return d.Action == other.Action && d.Calendar == other.Calendar && d.UID == other.UID && d.Start.Equal(other.Start)
}

// sortSteps puts the steps in the order of their time.
func sortSteps(steps []Step) {
	slices.SortStableFunc(steps, func(a, b Step) int {
		return cmp.Or(a.At.Compare(b.At), a.Event.Start.Compare(b.Event.Start))
	})
}
