// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package ical

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/teambition/rrule-go"
)

// A rule can be of a stranger, and the library that computes it checks little: some
// rules have it look for ever, some fill the memory, and some have it end the program.
// These are the limits within which it is used.
const (
	maxRule     = 1000       // the length of a rule
	maxInterval = 10_000_000 // every so many seconds, days, …
	maxTimes    = 100        // so many times on one day by its BYHOUR, BYMINUTE and BYSECOND
	maxSteps    = 100_000    // so many times are computed to get to the first that is asked for
	maxEvents   = 2000       // of one series, which is more than one for every hour of two months
)

var errRule = errors.New("ical: the rule cannot be computed")

// rule is an RRULE.
type rule struct {
	option rrule.ROption
	until  *moment
}

func parseRule(s string) (rule, error) {
	if s == "" || len(s) > maxRule {
		return rule{}, errRule
	}
	var r rule
	var parts []string
	for part := range strings.SplitSeq(strings.ToUpper(s), ";") {
		// It has to be compared with what the clocks show, which the library does not
		// know.
		if until, ok := strings.CutPrefix(part, "UNTIL="); ok {
			m, ok := parseTime(until, nil)
			if !ok {
				return rule{}, errRule
			}
			r.until = &m
		} else if part != "" {
			parts = append(parts, part)
		}
	}
	o, err := rrule.StrToROption(strings.Join(parts, ";"))
	if err != nil {
		return rule{}, fmt.Errorf("%w: %w", errRule, err)
	}
	times := max(1, len(o.Byhour)) * max(1, len(o.Byminute)) * max(1, len(o.Bysecond))
	if times > maxTimes || o.Interval > maxInterval || !o.Dtstart.IsZero() || !endsSoon(o) {
		return rule{}, errRule
	}
	r.option = *o
	return r, nil
}

// endsSoon reports whether the library finds the next time of a rule, or that there is
// none, within a second. It looks until the year 9999, which is short in steps of a day
// or more, and can take days in shorter ones.
func endsSoon(o *rrule.ROption) bool {
	if o.Freq < rrule.HOURLY {
		return true
	}
	// Every 24 hours at nine, from ten on: there is no such time.
	if o.Interval > 1 && len(o.Byhour)+len(o.Byminute)+len(o.Bysecond) > 0 {
		return false
	}
	// Every second of 30 February: nor is there one here. Days of the week are always
	// near.
	numbered := slices.ContainsFunc(o.Byweekday, func(d rrule.Weekday) bool { return d.N() != 0 })
	return !numbered && len(o.Bymonth)+len(o.Bymonthday)+len(o.Byyearday)+len(o.Byweekno)+len(o.Byeaster)+len(o.Bysetpos) == 0
}

// between returns the times of the rule between from and to, both included. All of them
// are what the clocks show, see shown. first is when it begins, in the zone in, which
// is not in the list when the rule does not lead to it.
func (r rule) between(first, from, to time.Time, in zone) (all []time.Time, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("%w: %v", errRule, p)
		}
	}()
	o := r.option
	o.Dtstart, o.Until = first, to
	if r.until != nil && r.last(in).Before(to) {
		o.Until = r.last(in)
	}
	if o.Count == 0 {
		o.Dtstart = nearer(first, from, o)
	}
	if o.Until.Before(o.Dtstart) {
		return nil, nil
	}
	compiled, err := rrule.NewRRule(o)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errRule, err)
	}
	next := compiled.Iterator()
	for range maxSteps {
		at, ok := next()
		if !ok || len(all) == maxEvents {
			break
		}
		if !at.Before(from) {
			all = append(all, at)
		}
	}
	return all, nil
}

// last returns the last time that a clock in the zone can show for the rule.
func (r rule) last(in zone) time.Time {
	switch {
	case r.until.day:
		return r.until.clock.AddDate(0, 0, 1).Add(-time.Second)
	case r.until.zone != nil: // in UTC, as it should be
		return shown(in, r.until.at(nil))
	}
	return r.until.clock
}

// nearer returns a time at which the rule could begin without another result from
// then on. A series that has gone on for years would take long to compute.
func nearer(first, from time.Time, o rrule.ROption) time.Time {
	unit := map[rrule.Frequency]int64{
		rrule.WEEKLY: 7 * 24 * 3600, rrule.DAILY: 24 * 3600, rrule.HOURLY: 3600, rrule.MINUTELY: 60, rrule.SECONDLY: 1,
	}[o.Freq]
	if unit == 0 {
		return first // months and years have no fixed length, and there are few of them
	}
	step := unit * int64(max(1, o.Interval))
	if steps := (from.Unix() - first.Unix()) / step; steps > 0 {
		return time.Unix(first.Unix()+steps*step, 0).UTC()
	}
	return first
}
