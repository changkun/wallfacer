// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package schedule says when something happens by the clock on the wall: at a time
// of day in a time zone, and with timers that are right after the computer slept.
package schedule

import (
	"fmt"
	"slices"
	"time"
	_ "time/tzdata" // Windows has no list of time zones that Go could read.
)

// A Daily is a time of day, on every day or on some days of the week.
//
//ts:export
type Daily struct {
	At   string         `json:"at"`             // "09:00", from 00:00 to 23:59
	Days []time.Weekday `json:"days,omitempty"` // 0 is Sunday; empty for every day
	Zone string         `json:"zone"`           // of the person who chose the time, as in "Europe/Berlin"
}

// Validate says what is wrong with d.
func (d Daily) Validate() error {
	if at, err := time.Parse("15:04", d.At); err != nil || at.Format("15:04") != d.At {
		return fmt.Errorf("the time %q is not one like 09:00", d.At)
	}
	for i, day := range d.Days {
		if day < time.Sunday || day > time.Saturday {
			return fmt.Errorf("there is no day %d of the week", day)
		}
		if slices.Contains(d.Days[:i], day) {
			return fmt.Errorf("%s is given twice", day)
		}
	}
	// Go takes both of these for a zone, and they are another one on each computer.
	if d.Zone == "" || d.Zone == "Local" {
		return fmt.Errorf("the time %s has no time zone", d.At)
	}
	if _, err := time.LoadLocation(d.Zone); err != nil {
		return fmt.Errorf("the time zone %q is not known", d.Zone)
	}
	return nil
}

// Next returns the first time after now. It is the zero time when d is not valid.
func (d Daily) Next(now time.Time) time.Time {
	// The time of today may have passed, on the only day of the week.
	for days := range 8 {
		if at := d.on(now, days); at.After(now) {
			return at
		}
	}
	return time.Time{}
}

// Previous returns the last time that is not after now. It is the zero time when d
// is not valid.
func (d Daily) Previous(now time.Time) time.Time {
	for days := range 8 {
		if at := d.on(now, -days); !at.IsZero() && !at.After(now) {
			return at
		}
	}
	return time.Time{}
}

// on returns the time of d so many days after the one of now, or the zero time when
// d has none on that day.
func (d Daily) on(now time.Time, days int) time.Time {
	zone, err := time.LoadLocation(d.Zone)
	if err != nil {
		return time.Time{}
	}
	at, err := time.Parse("15:04", d.At)
	if err != nil {
		return time.Time{}
	}
	year, month, day := now.In(zone).Date()
	noon := time.Date(year, month, day+days, 12, 0, 0, 0, zone)
	if len(d.Days) > 0 && !slices.Contains(d.Days, noon.Weekday()) {
		return time.Time{}
	}
	year, month, day = noon.Date()
	return clockTime(year, month, day, at.Hour(), at.Minute(), zone)
}

// clockTime returns when the clock on the wall shows a time. When it is put forward
// and never shows it, that is the moment at which it is. When it is put back and
// shows it twice, that is the first of the two. [time.Date] leaves open which one it
// returns in both cases.
func clockTime(year int, month time.Month, day, hour, minute int, zone *time.Location) time.Time {
	t := time.Date(year, month, day, hour, minute, 0, 0, zone)
	from, to := t.ZoneBounds()
	if t.Hour() != hour || t.Minute() != minute {
		if t.Hour()*60+t.Minute() < hour*60+minute {
			return to
		}
		return from
	}
	if from.IsZero() {
		return t
	}
	_, before := from.Add(-time.Second).Zone()
	_, now := t.Zone()
	if first := t.Add(time.Duration(now-before) * time.Second); before > now && first.Before(from) {
		return first
	}
	return t
}
