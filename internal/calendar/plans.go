// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package calendar

import (
	"errors"
	"slices"
	"strings"
	"time"
)

// A Plan is what should happen at an event. Without one, nothing does.
//
//ts:export EventPlan
type Plan struct {
	Calendar string `json:"calendar"`
	UID      string `json:"uid"`
	// Occurrence names the one occurrence of a series that the plan is for. It then
	// counts in place of the plan for the whole series.
	Occurrence *time.Time `json:"occurrence,omitempty"`
	// Workspace is the ID of the workspace for which it was planned.
	Workspace string `json:"workspace"`

	// Remind is how many minutes before the event the person is reminded. For an
	// event of whole days that is counted from the midnight at which it begins, so
	// -540 is nine in the morning of the day itself.
	Remind *int `json:"remind,omitzero"`
	// Prepare has a brief about the event written, which is ready before it begins.
	Prepare bool `json:"prepare,omitzero"`
	// Notes has a note ready when the event begins, and WriteUp has it written up when
	// the event is over.
	Notes   bool `json:"notes,omitzero"`
	WriteUp bool `json:"write_up,omitzero"`
	// Task is the prompt of a task that starts when the event begins.
	Task string `json:"task,omitempty"`
	// Since is when it was planned. No task starts for an event that had begun by then.
	Since time.Time `json:"since,omitzero"`
}

// The most that Remind can be.
const (
	earliestReminder = 7 * 24 * 60
	latestReminder   = -(24*60 - 1) // of an event of whole days
)

// ErrBadReminder means that a reminder would come too early, or after the event has
// begun.
var ErrBadReminder = errors.New("calendar: the event has no such reminder")

// empty reports whether nothing is planned.
func (p Plan) empty() bool {
	return p.Remind == nil && !p.Prepare && !p.Notes && !p.WriteUp && strings.TrimSpace(p.Task) == ""
}

func (p Plan) check(allDay bool) error {
	if p.Remind != nil && (*p.Remind > earliestReminder || *p.Remind < 0 && !allDay || *p.Remind < latestReminder) {
		return ErrBadReminder
	}
	return nil
}

// isFor reports whether p names the same event as calendar, uid and occurrence do.
func (p Plan) isFor(calendar, uid string, occurrence *time.Time) bool {
	if p.Calendar != calendar || p.UID != uid || (p.Occurrence == nil) != (occurrence == nil) {
		return false
	}
	return occurrence == nil || p.Occurrence.Equal(*occurrence)
}

// plannedFor is a plan with when its event was last there.
type plannedFor struct {
	Plan
	Seen time.Time `json:"seen"`
}

type planFile struct {
	Plans []plannedFor `json:"plans"`
	Did   []did        `json:"did,omitempty"`
	Day   time.Time    `json:"day,omitzero"` // for when the person was told of their day last
}

// plans are the plans of the person for all events.
type plans struct {
	file kept[planFile]
}

const (
	// planOutlives is how long a plan stays after its event was there last. A
	// calendar that cannot be read for some days loses none.
	planOutlives = 30 * 24 * time.Hour
	// seriesOutlives is that for a plan that can be for a series of a connected
	// calendar. The next of it can be too far ahead to be read, up to a year.
	seriesOutlives = 400 * 24 * time.Hour
	// didOutlives is how long it is known what was done. No step is wanted for
	// longer after the start of its event, except in one of many days.
	didOutlives = 60 * 24 * time.Hour
)

// forEvent returns the plan that counts for e, or nil.
func (f planFile) forEvent(e Event) *Plan {
	var series *Plan
	for _, p := range f.Plans {
		if p.isFor(e.Calendar, e.UID, e.Occurrence) {
			return &p.Plan
		}
		if p.isFor(e.Calendar, e.UID, nil) {
			series = &p.Plan
		}
	}
	return series
}

// set puts p in the place of the plan for the same event, or takes that away when
// nothing is planned any more. A plan for a series also counts for the occurrences
// that had one of their own. An empty plan for one occurrence stays: it says that
// nothing happens there while the series has a plan.
func (ps *plans) set(p Plan, now time.Time) error {
	return ps.file.change(func(f planFile) (planFile, error) {
		f.Plans = slices.DeleteFunc(slices.Clone(f.Plans), func(old plannedFor) bool {
			return old.isFor(p.Calendar, p.UID, p.Occurrence) || p.Occurrence == nil && old.isFor(p.Calendar, p.UID, old.Occurrence)
		})
		p.Since = now
		if !p.empty() || p.Occurrence != nil {
			f.Plans = append(f.Plans, plannedFor{p, now})
		}
		return f, nil
	})
}

// isNamedLike reports whether a plan for e is one for other, too.
func (e Entry) isNamedLike(other Entry) bool {
	return Plan{Calendar: e.Calendar, UID: e.UID, Occurrence: e.Occurrence}.isFor(other.Calendar, other.UID, other.Occurrence)
}

// follow has what is planned for an event go on with it under the name that its service
// gave it with a change, and what was done for it stay done. One of a series that has a
// name of its own by now takes the plan of the series with it.
func (ps *plans) follow(before, after Entry, now time.Time) error {
	alone := before.Occurrence != nil
	return ps.file.change(func(f planFile) (planFile, error) {
		f.Plans, f.Did = slices.Clone(f.Plans), slices.Clone(f.Did)
		if alone {
			counts := f.forEvent(Event{Calendar: before.Calendar, UID: before.UID, Occurrence: before.Occurrence})
			f.Plans = slices.DeleteFunc(f.Plans, func(p plannedFor) bool { return p.isFor(before.Calendar, before.UID, before.Occurrence) })
			if counts != nil {
				p := *counts
				p.UID, p.Occurrence = after.UID, after.Occurrence
				f.Plans = append(f.Plans, plannedFor{p, now})
			}
		} else {
			for i := range f.Plans {
				if p := &f.Plans[i]; p.isFor(before.Calendar, before.UID, p.Occurrence) {
					p.UID = after.UID
				}
			}
		}
		for i := range f.Did {
			d := &f.Did[i]
			if d.Calendar == before.Calendar && d.UID == before.UID && (!alone || d.Start.Equal(before.Start)) {
				d.UID = after.UID
			}
		}
		return f, nil
	})
}

// forget takes away the plans that drop names.
func (ps *plans) forget(drop func(Plan) bool) error {
	return ps.file.change(func(f planFile) (planFile, error) {
		f.Plans = slices.DeleteFunc(slices.Clone(f.Plans), func(p plannedFor) bool { return drop(p.Plan) })
		return f, nil
	})
}

// note keeps that a step was taken.
func (ps *plans) note(d did) error {
	return ps.file.change(func(f planFile) (planFile, error) {
		f.Did = append(slices.Clone(f.Did), d)
		return f, nil
	})
}

// tidy notes which plans still have an event, and drops what is of no use any more.
func (ps *plans) tidy(now time.Time, there func(Plan) bool) error {
	return ps.file.change(func(f planFile) (planFile, error) {
		var kept []plannedFor
		for _, p := range f.Plans {
			if there(p.Plan) {
				p.Seen = now
			}
			outlives := planOutlives
			if p.Occurrence == nil && p.Calendar != OwnCalendar {
				outlives = seriesOutlives
			}
			if now.Sub(p.Seen) < outlives {
				kept = append(kept, p)
			}
		}
		f.Plans = kept
		f.Did = slices.DeleteFunc(slices.Clone(f.Did), func(d did) bool { return now.Sub(d.Start) > didOutlives })
		return f, nil
	})
}
