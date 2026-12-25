// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package google

import (
	"slices"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/calendar"
)

// The times in the rules of RFC 5545.
const (
	ruleDate = "20060102"
	ruleTime = "20060102T150405Z"
)

// weekdays has the names of the days in a rule, from Sunday on.
var weekdays = []string{"SU", "MO", "TU", "WE", "TH", "FR", "SA"}

// repeats returns e as the series that lines describe. zone is that of its start.
func repeats(e calendar.Entry, lines []string, zone string) calendar.Entry {
	rule := ""
	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "EXDATE"): // What was taken out stays out by itself.
		case strings.HasPrefix(line, "RRULE:") && rule == "":
			rule = strings.TrimPrefix(line, "RRULE:")
		default:
			e.OtherRepeat = true
			return e
		}
	}
	weekly, days, until, ok := readRule(rule)
	if !ok {
		e.OtherRepeat = true
		return e
	}
	return e.Repeats(weekly, days, until, zone)
}

// readRule reads a rule that an [calendar.Entry] can say, which is on days of the week and
// until a day. For any other it returns false.
func readRule(rule string) (weekly bool, days []time.Weekday, until *time.Time, ok bool) {
	for part := range strings.SplitSeq(rule, ";") {
		name, value, _ := strings.Cut(part, "=")
		switch {
		case name == "FREQ" && (value == "DAILY" || value == "WEEKLY"):
			ok, weekly = true, value == "WEEKLY"
		case name == "INTERVAL" && value == "1", name == "WKST": // The start of the week counts only with an interval.
		case name == "BYDAY":
			for day := range strings.SplitSeq(value, ",") {
				i := slices.Index(weekdays, day)
				if i < 0 { // as in 2TU, the second Tuesday
					return false, nil, nil, false
				}
				days = append(days, time.Weekday(i))
			}
		case name == "UNTIL":
			at, err := time.Parse(ruleTime, value)
			if day, notADay := time.ParseInLocation(ruleDate, value, time.Local); notADay == nil {
				at, err = day.Add(24*time.Hour-time.Minute), nil // The day is part of it.
			}
			if err != nil {
				return false, nil, nil, false
			}
			until = &at
		default:
			return false, nil, nil, false
		}
	}
	return weekly, days, until, ok
}

// recurrence returns the lines for a series, or nil for an event that takes place once.
// before are those that it had. The dates that were taken out stay, except when they were
// times and become days.
func recurrence(e calendar.Entry, before []string) any {
	if e.Repeat == nil {
		return nil
	}
	rule := "RRULE:FREQ=DAILY"
	if len(e.Repeat.Days) > 0 {
		var days []string
		for _, day := range slices.Sorted(slices.Values(e.Repeat.Days)) {
			days = append(days, weekdays[day])
		}
		rule = "RRULE:FREQ=WEEKLY;BYDAY=" + strings.Join(days, ",")
	}
	if e.Until != nil {
		if e.AllDay {
			rule += ";UNTIL=" + e.Until.Format(ruleDate)
		} else {
			rule += ";UNTIL=" + e.Until.UTC().Format(ruleTime)
		}
	}
	lines := []string{rule}
	for _, line := range before {
		if strings.HasPrefix(line, "EXDATE") && strings.Contains(line, "VALUE=DATE:") == e.AllDay {
			lines = append(lines, line)
		}
	}
	return lines
}
