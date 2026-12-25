// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package calendar

import (
	"cmp"
	"fmt"
	"time"
)

// Label is how to call the event. A calendar that is shared without the titles has none.
func (e Event) Label() string { return cmp.Or(e.Title, "Busy") }

// When says how soon the event begins, for a message to the person.
func (e Event) When(now time.Time) string {
	start := e.Start.Local()
	if e.AllDay {
		switch today := midnight(now); {
		case !start.After(today):
			return "Today"
		case start.Equal(today.AddDate(0, 0, 1)):
			return "Tomorrow"
		}
		return start.Format("Monday, 2 January")
	}
	clock := start.Format("15:04")
	switch left := e.Start.Sub(now).Round(time.Minute); {
	case left < 0:
		return "Began at " + clock
	case left == 0:
		return "Now, " + clock
	case left == time.Minute:
		return "In 1 minute, " + clock
	case left <= 90*time.Minute:
		return fmt.Sprintf("In %d minutes, %s", left/time.Minute, clock)
	case midnight(start).Equal(midnight(now)):
		return "Today, " + clock
	case midnight(start).Equal(midnight(now).AddDate(0, 0, 1)):
		return "Tomorrow, " + clock
	}
	return start.Format("Monday, 2 January, 15:04")
}

func midnight(t time.Time) time.Time {
	year, month, day := t.Local().Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.Local)
}
