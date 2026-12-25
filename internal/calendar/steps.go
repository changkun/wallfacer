// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package calendar

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

// An Action is something that can happen at an event.
type Action string

// What can happen at an event.
const (
	Remind    Action = "remind"  // the person is told that it begins
	Prepare   Action = "prepare" // a brief is written
	TakeNotes Action = "notes"   // a note is made
	WriteUp   Action = "write_up"
	StartTask Action = "task"
)

// A Step is one thing that should happen for one event.
type Step struct {
	Action Action
	Event  Event
	Plan   Plan
	At     time.Time
	Until  time.Time // after that it is of no use any more
}

const (
	// briefTakes is how long before an event its brief is begun, so that it can be
	// read a quarter of an hour before.
	briefTakes = 20 * time.Minute
	// overrun is how long after its end an event is taken to be over.
	overrun = 5 * time.Minute
	// writeUpWaits is how long after an event it can still be written up, for a
	// computer that was closed at its end.
	writeUpWaits = 20 * time.Hour
	// taskWaits is how long after the start of an event its task can still start,
	// however short the event is.
	taskWaits = time.Hour
	// dayBegins is when something happens at an event of whole days.
	dayBegins = 9 * time.Hour
)

// steps returns what p has happen at e.
func (p Plan) steps(e Event) []Step {
	begins, over, late := e.Start, e.End.Add(overrun), e.Start.Add(5*time.Minute)
	if e.AllDay {
		begins, over, late = e.Start.Add(dayBegins), e.End, e.End
	}
	var steps []Step
	add := func(wanted bool, a Action, at, until time.Time) {
		if wanted {
			steps = append(steps, Step{Action: a, Event: e, Plan: p, At: at, Until: until})
		}
	}
	// The message that the note is there says that the event begins, too.
	if p.Remind != nil && (*p.Remind > 0 || !p.Notes || e.AllDay) {
		add(true, Remind, e.Start.Add(-time.Duration(*p.Remind)*time.Minute), late)
	}
	add(p.Prepare, Prepare, begins.Add(-briefTakes), late)
	add(p.Notes, TakeNotes, begins, over)
	add(strings.TrimSpace(p.Task) != "" && !begins.Before(p.Since), StartTask, begins, latest(over, begins.Add(taskWaits)))
	add(p.WriteUp, WriteUp, over, over.Add(writeUpWaits))
	return steps
}

func latest(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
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
