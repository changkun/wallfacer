// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package ical

import (
	"slices"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // Windows has no list of time zones that Go could read.
)

// A zone says how far the clocks of a place are from UTC.
type zone interface {
	offset(at time.Time) time.Duration
}

// place is a zone that this computer knows.
type place struct{ *time.Location }

func (p place) offset(at time.Time) time.Duration {
	_, seconds := at.In(p.Location).Zone()
	return time.Duration(seconds) * time.Second
}

// Repetitions are computed with the time that a clock shows, which is written here as
// if it were one in UTC, because a meeting at nine stays at nine when the clocks
// change. The two functions below lead there and back.

// shown returns what a clock in z shows at a time.
func shown(z zone, at time.Time) time.Time { return at.UTC().Add(z.offset(at)) }

// instant returns when a clock in z shows a time, as RFC 5545 has it: of two times the
// first, and one that is left out as if the clock had not been put forward yet.
func instant(z zone, clock time.Time) time.Time {
	const day = 24 * time.Hour // the clocks never change twice in two days
	before, after := z.offset(clock.Add(-day)), z.offset(clock.Add(day))
	for _, offset := range []time.Duration{before, after} {
		if at := clock.Add(-offset); z.offset(at) == offset {
			return at
		}
	}
	return clock.Add(-before)
}

// zones finds the zones of a file by the names that it has for them.
type zones struct {
	described map[string]zone // those of which the file has a description
	known     map[string]zone // those that were asked for
	usual     zone            // the one of the calendar, or nil
}

func newZones(calendar *component) *zones {
	z := &zones{described: map[string]zone{}, known: map[string]zone{}}
	for _, c := range calendar.children {
		if c.name == "VTIMEZONE" {
			if d := newDescribed(c); len(d.changes) > 0 {
				z.described[c.value("TZID")] = d
			}
		}
	}
	z.usual = z.find(calendar.value("X-WR-TIMEZONE"))
	return z
}

// find returns the zone with a name, or that of the calendar when nobody knows the
// name. That can be nil. The description of the file comes last: services often write
// only the part of a zone's rules that is valid now.
func (z *zones) find(name string) zone {
	if name == "" {
		return z.usual
	}
	found, ok := z.known[name]
	if !ok {
		found = z.search(name)
		z.known[name] = found
	}
	return found
}

func (z *zones) search(name string) zone {
	if windows, ok := windowsZones[name]; ok {
		name = windows
	}
	// Some programs write "/example.org/2026/Europe/Berlin". "Local" is no name, but
	// Go takes it for one.
	for rest, more := name, true; more; _, rest, more = strings.Cut(rest, "/") {
		if l, err := time.LoadLocation(rest); err == nil && rest != "" && rest != "Local" {
			return place{l}
		}
	}
	if d, ok := z.described[name]; ok {
		return d
	}
	return z.usual
}

// described is a zone as a file describes it.
type described struct {
	first   time.Duration // before the first change
	changes []change      // in their order
}

type change struct {
	at     time.Time
	offset time.Duration // from then on
}

// The years for which the changes of a zone are computed. Outlook describes zones
// from 1601 on.
const firstYear, lastYear = 1970, 2100

func newDescribed(c *component) *described {
	d := &described{}
	var before []time.Duration
	for _, part := range c.children {
		from, ok := utcOffset(part.value("TZOFFSETFROM"))
		to, ok2 := utcOffset(part.value("TZOFFSETTO"))
		if !ok || !ok2 {
			continue
		}
		for _, clock := range changesOf(part, from) {
			// The time of a change is what the clocks show that have not changed yet.
			d.changes = append(d.changes, change{clock.Add(-from), to})
			before = append(before, from)
		}
	}
	if len(d.changes) == 0 {
		return d
	}
	earliest := 0
	for i, c := range d.changes {
		if c.at.Before(d.changes[earliest].at) {
			earliest = i
		}
	}
	d.first = before[earliest]
	slices.SortStableFunc(d.changes, func(a, b change) int { return a.at.Compare(b.at) })
	return d
}

// changesOf returns when the part of a zone begins, as its clocks show it.
func changesOf(part *component, from time.Duration) []time.Time {
	start, ok := parseTime(part.value("DTSTART"), nil)
	if !ok {
		return nil
	}
	var all []time.Time
	for p := range part.all("RDATE") {
		for v := range strings.SplitSeq(p.value, ",") {
			if at, ok := parseTime(v, nil); ok {
				all = append(all, at.clock)
			}
		}
	}
	first := start.clock
	r, err := parseRule(part.value("RRULE"))
	if err != nil {
		return append(all, first)
	}
	// The rules are yearly, so they are the same when they begin later.
	if first.Year() < firstYear {
		first = first.AddDate(firstYear-first.Year(), 0, 0)
	}
	more, err := r.between(first, time.Time{}, time.Date(lastYear, time.December, 31, 0, 0, 0, 0, time.UTC), place{time.FixedZone("", int(from.Seconds()))})
	if err != nil {
		return append(all, start.clock)
	}
	return append(append(all, start.clock), more...)
}

func (d *described) offset(at time.Time) time.Duration {
	i, found := slices.BinarySearchFunc(d.changes, at, func(c change, at time.Time) int { return c.at.Compare(at) })
	if !found {
		i--
	}
	if i < 0 {
		return d.first
	}
	return d.changes[i].offset
}

// utcOffset reads an offset such as +0100 or -033000.
func utcOffset(s string) (time.Duration, bool) {
	sign := time.Second
	if strings.HasPrefix(s, "-") {
		sign = -time.Second
	}
	digits := strings.TrimLeft(s, "+-")
	if len(digits) != 4 && len(digits) != 6 {
		return 0, false
	}
	n, err := strconv.Atoi(digits + "00"[:6-len(digits)])
	if err != nil {
		return 0, false
	}
	seconds := n/10000*3600 + n/100%100*60 + n%100
	return time.Duration(seconds) * sign, seconds < 24*3600
}

// moment is a time as a file has it.
type moment struct {
	clock time.Time // what a clock shows, see shown
	day   bool      // a whole day
	zone  zone      // nil when it is the one of whoever reads it
}

// at returns the time for somebody in the zone here.
func (m moment) at(here zone) time.Time {
	if m.zone != nil {
		here = m.zone
	}
	return instant(here, m.clock)
}

// parseTime reads a day, a time in UTC, or one in a zone.
func parseTime(s string, in zone) (moment, bool) {
	s = strings.TrimSpace(s)
	if day, err := time.Parse("20060102", s); err == nil {
		return moment{clock: day, day: true}, true
	}
	if utc, isUTC := strings.CutSuffix(s, "Z"); isUTC {
		s, in = utc, place{time.UTC}
	}
	clock, err := time.Parse("20060102T150405", s)
	return moment{clock: clock, zone: in}, err == nil
}

// span is how long something takes. Days are those of the calendar, which can have 23
// or 25 hours.
type span struct {
	days  int
	exact time.Duration
}

// parseSpan reads a duration such as P1DT2H30M or P2W.
func parseSpan(s string) (span, bool) {
	s = strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(s)), "+")
	s, isSpan := strings.CutPrefix(s, "P")
	if !isSpan {
		return span{}, false
	}
	var out span
	units := map[byte]time.Duration{}
	for s != "" {
		if s[0] == 'T' {
			units = map[byte]time.Duration{'H': time.Hour, 'M': time.Minute, 'S': time.Second}
			s = s[1:]
			continue
		}
		end := strings.IndexFunc(s, func(r rune) bool { return r < '0' || r > '9' })
		if end <= 0 || end > 6 {
			return span{}, false
		}
		n, _ := strconv.Atoi(s[:end]) // up to six digits
		switch unit := s[end]; {
		case unit == 'W':
			out.days += 7 * n
		case unit == 'D':
			out.days += n
		case units[unit] > 0:
			out.exact += time.Duration(n) * units[unit]
		default:
			return span{}, false
		}
		s = s[end+1:]
	}
	return out, true
}

// after returns when something ends that begins at m and takes this long.
func (s span) after(m moment, here zone) time.Time {
	m.clock = m.clock.AddDate(0, 0, s.days)
	return m.at(here).Add(s.exact)
}
