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

// Clock is the time of day at which the event begins, for a message to the person. It has 24
// hours, because no server knows whether its person reads 12: only their browser does.
func (e Event) Clock() string { return e.Start.Local().Format("15:04") }

// near is up to when the minutes say more than the time of day, which the console may write
// in another way beside the message.
const near = 90 * time.Minute

// When says how soon the event begins, for a message to the person.
func (e Event) When(now time.Time) string {
	start := e.Start.Local()
	if e.AllDay {
		switch today := Midnight(now); {
		case !start.After(today):
			return "Today"
		case start.Equal(today.AddDate(0, 0, 1)):
			return "Tomorrow"
		}
		return start.Format("Monday, 2 January")
	}
	switch left := e.Start.Sub(now).Round(time.Minute); {
	case left < -near:
		return "Began at " + e.Clock()
	case left < 0:
		return "Began " + inMinutes(-left) + " ago"
	case left == 0:
		return "Now"
	case left <= near:
		return "In " + inMinutes(left)
	case Midnight(start).Equal(Midnight(now)):
		return "Today, " + e.Clock()
	case Midnight(start).Equal(Midnight(now).AddDate(0, 0, 1)):
		return "Tomorrow, " + e.Clock()
	}
	return start.Format("Monday, 2 January, ") + e.Clock()
}

func inMinutes(d time.Duration) string {
	if d == time.Minute {
		return "1 minute"
	}
	return fmt.Sprintf("%d minutes", d/time.Minute)
}

// Midnight returns the beginning of the day of t on this computer.
func Midnight(t time.Time) time.Time {
	year, month, day := t.Local().Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.Local)
}
