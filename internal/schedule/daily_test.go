// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package schedule_test

import (
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/schedule"
)

func at(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestDailyNextAndPrevious(t *testing.T) {
	weekdays := []time.Weekday{1, 2, 3, 4, 5}
	// In 2026 the clock in Berlin goes forward on 29 March and back on 25 October.
	for _, c := range []struct {
		name       string
		daily      schedule.Daily
		now        string
		next, last string
	}{
		{"later today", schedule.Daily{At: "09:00", Zone: "Europe/Berlin"},
			"2026-12-25T07:59:59Z", "2026-12-25T08:00:00Z", "2026-12-24T08:00:00Z"},
		{"at the time itself", schedule.Daily{At: "09:00", Zone: "Europe/Berlin"},
			"2026-12-25T08:00:00Z", "2026-12-26T08:00:00Z", "2026-12-25T08:00:00Z"},
		{"over a weekend", schedule.Daily{At: "09:00", Days: weekdays, Zone: "Europe/Berlin"},
			"2026-12-25T09:00:00Z", "2026-12-28T08:00:00Z", "2026-12-25T08:00:00Z"},
		{"once a week, on its day", schedule.Daily{At: "09:00", Days: []time.Weekday{5}, Zone: "Europe/Berlin"},
			"2026-12-25T08:30:00Z", "2027-01-01T08:00:00Z", "2026-12-25T08:00:00Z"},
		{"once a week, before its time", schedule.Daily{At: "09:00", Days: []time.Weekday{5}, Zone: "Europe/Berlin"},
			"2026-12-25T07:30:00Z", "2026-12-25T08:00:00Z", "2026-12-18T08:00:00Z"},
		{"the day of the zone and not of now", schedule.Daily{At: "00:30", Days: []time.Weekday{6}, Zone: "Asia/Tokyo"},
			"2026-12-25T15:00:00Z", "2026-12-25T15:30:00Z", "2026-12-18T15:30:00Z"},
		{"the same time when summer begins", schedule.Daily{At: "09:00", Zone: "Europe/Berlin"},
			"2026-03-28T12:00:00Z", "2026-03-29T07:00:00Z", "2026-03-28T08:00:00Z"},
		{"a time that the clock leaves out", schedule.Daily{At: "02:30", Zone: "Europe/Berlin"},
			"2026-03-28T12:00:00Z", "2026-03-29T01:00:00Z", "2026-03-28T01:30:00Z"},
		{"a time that the clock shows twice", schedule.Daily{At: "02:30", Zone: "Europe/Berlin"},
			"2026-10-24T12:00:00Z", "2026-10-25T00:30:00Z", "2026-10-24T00:30:00Z"},
		{"between the two times that are the same", schedule.Daily{At: "02:30", Zone: "Europe/Berlin"},
			"2026-10-25T00:45:00Z", "2026-10-26T01:30:00Z", "2026-10-25T00:30:00Z"},
		{"a time that America leaves out", schedule.Daily{At: "02:30", Zone: "America/New_York"},
			"2026-03-07T12:00:00Z", "2026-03-08T07:00:00Z", "2026-03-07T07:30:00Z"},
		{"the last minute of the year", schedule.Daily{At: "23:59", Zone: "Europe/Berlin"},
			"2026-12-31T22:59:30Z", "2027-01-01T22:59:00Z", "2026-12-31T22:59:00Z"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if err := c.daily.Validate(); err != nil {
				t.Fatal(err)
			}
			now := at(t, c.now)
			if got, want := c.daily.Next(now), at(t, c.next); !got.Equal(want) {
				t.Errorf("next is %s, want %s", got.UTC(), want)
			}
			if got, want := c.daily.Previous(now), at(t, c.last); !got.Equal(want) {
				t.Errorf("previous is %s, want %s", got.UTC(), want)
			}
		})
	}
}

func TestDailyRefuses(t *testing.T) {
	for name, d := range map[string]schedule.Daily{
		"no time":             {Zone: "Europe/Berlin"},
		"a time with seconds": {At: "09:00:00", Zone: "Europe/Berlin"},
		"one digit":           {At: "9:00", Zone: "Europe/Berlin"},
		"an hour too many":    {At: "24:00", Zone: "Europe/Berlin"},
		"an eighth day":       {At: "09:00", Days: []time.Weekday{7}, Zone: "Europe/Berlin"},
		"a day twice":         {At: "09:00", Days: []time.Weekday{1, 1}, Zone: "Europe/Berlin"},
		"no zone":             {At: "09:00"},
		"the zone of here":    {At: "09:00", Zone: "Local"},
		"an unknown zone":     {At: "09:00", Zone: "Europe/Atlantis"},
	} {
		if d.Validate() == nil {
			t.Errorf("%s: %+v is taken", name, d)
		}
	}
}
