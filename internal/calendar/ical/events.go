// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package ical

import (
	"slices"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/logger"
)

// What a whole file can take. No calendar of a person comes near.
const (
	maxAll  = 10_000           // events between the two times
	maxWork = 10 * time.Second // to compute the series; those that are left are shown once
)

// Events returns what takes place between from and to, those that began earlier or end
// later too, in the order in which they begin. Whole days, and times without a zone,
// are those of the zone of from.
func (f *File) Events(from, to time.Time) []calendar.Event {
	var all []calendar.Event
	enough := time.Now().Add(maxWork)
	for _, s := range f.series() {
		if len(all) >= maxAll {
			logger.Main.Warn("a calendar file has more events than are read", "read", len(all))
			break
		}
		if s.main != nil && s.main.rule != nil && time.Now().After(enough) {
			s.main.rule = nil
		}
		all = append(all, s.events(from, to)...)
	}
	for i := range all {
		all[i] = f.own(all[i])
	}
	return calendar.Clean(all, from, to)
}

// own marks the person whose calendar it is.
func (f *File) own(e calendar.Event) calendar.Event {
	if f.Owner == "" {
		return e
	}
	e.People = slices.Clone(e.People) // shared by the occurrences of a series
	for i, p := range e.People {
		e.People[i].Me = strings.EqualFold(p.Email, f.Owner)
	}
	return e
}

// series is everything that a file has about one UID.
type series struct {
	main    *entry // nil when the person was invited to single occurrences only
	changed []*entry
}

func (f *File) series() []*series {
	var all []*series
	byUID := map[string]*series{}
	for _, e := range f.entries {
		s := byUID[e.uid]
		if s == nil || e.uid == "" {
			s = &series{}
			byUID[e.uid] = s
			all = append(all, s)
		}
		s.add(e)
	}
	return all
}

// add takes e in, unless there is a later version of it.
func (s *series) add(e *entry) {
	if e.instead == nil {
		if s.main == nil || e.version >= s.main.version {
			s.main = e
		}
		return
	}
	utc := place{time.UTC}
	same := slices.IndexFunc(s.changed, func(c *entry) bool {
		return c.instead.day == e.instead.day && c.instead.at(utc).Equal(e.instead.at(utc))
	})
	switch {
	case same < 0:
		s.changed = append(s.changed, e)
	case e.version >= s.changed[same].version:
		s.changed[same] = e
	}
}

// events returns the occurrences of the series that take place between from and to. It
// can have some more.
func (s *series) events(from, to time.Time) []calendar.Event {
	if s.main != nil && s.main.cancelled {
		return nil
	}
	here := place{from.Location()}
	var all []calendar.Event
	take := func(e *entry, start moment, occurrence *moment) {
		event := e.event
		event.Start, event.End = start.at(here).In(from.Location()), e.length.after(start, here).In(from.Location())
		if occurrence != nil {
			event.Occurrence = new(occurrence.at(here).In(from.Location()))
		}
		all = append(all, event)
	}
	for _, e := range s.changed {
		if !e.cancelled {
			take(e, e.start, e.instead)
		}
	}
	switch m := s.main; {
	case m == nil:
	case !m.repeats():
		take(m, m.start, nil)
	default:
		for _, start := range s.occurrences(from, to) {
			take(m, start, &start)
		}
	}
	return all
}

// occurrences returns the times of the series that are neither excepted nor changed.
func (s *series) occurrences(from, to time.Time) []moment {
	m, here := s.main, zone(place{from.Location()})
	starts := append([]moment{m.start}, m.more...)
	if m.rule != nil {
		in := here
		if m.start.zone != nil {
			in = m.start.zone
		}
		// One that began before from can last until then. A day more on both sides is
		// for the difference between the zones.
		early := from.Add(-m.length.exact).AddDate(0, 0, -m.length.days-1)
		clocks, err := m.rule.between(m.start.clock, shown(in, early), shown(in, to.AddDate(0, 0, 1)), in)
		if err != nil {
			logger.Main.Debug("a series of a calendar file is shown once", "error", err)
		}
		for _, clock := range clocks {
			starts = append(starts, moment{clock: clock, day: m.start.day, zone: m.start.zone})
		}
	}
	gone := newTimes(here, m.start.day)
	for _, e := range m.except {
		gone.add(e)
	}
	for _, e := range s.changed {
		gone.add(*e.instead)
	}
	return slices.DeleteFunc(starts, func(start moment) bool {
		out := gone.has(start)
		gone.add(start) // a time that is there twice counts once
		return out
	})
}

// times is a set of times of a series. A day stands for whatever the series has on it.
type times struct {
	here     zone
	allDay   bool // the series is one of whole days
	instants map[int64]bool
	days     map[string]bool
}

func newTimes(here zone, allDay bool) *times {
	return &times{here: here, allDay: allDay, instants: map[int64]bool{}, days: map[string]bool{}}
}

func (t *times) add(m moment) {
	if t.allDay || m.day {
		t.days[m.clock.Format(time.DateOnly)] = true
		return
	}
	t.instants[m.at(t.here).Unix()] = true
}

func (t *times) has(m moment) bool {
	return t.days[m.clock.Format(time.DateOnly)] || !t.allDay && t.instants[m.at(t.here).Unix()]
}
