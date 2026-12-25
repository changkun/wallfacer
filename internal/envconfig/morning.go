// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package envconfig

import (
	"strconv"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/schedule"
)

// A Morning is the time of day at which the person is told of their day, by the clock of
// the computer. Without a time they are not.
//
//ts:export
type Morning struct {
	At   string         `json:"at"`             // "08:30"
	Days []time.Weekday `json:"days,omitempty"` // 0 is Sunday; empty for every day
}

// Validate says what is wrong with m.
func (m Morning) Validate() error {
	if m.At == "" {
		return nil
	}
	return schedule.Daily{At: m.At, Days: m.Days, Zone: "UTC"}.Validate()
}

// String is how the settings file has it, as in "08:30 1,2,3,4,5".
func (m Morning) String() string {
	days := make([]string, len(m.Days))
	for i, day := range m.Days {
		days[i] = strconv.Itoa(int(day))
	}
	return strings.TrimSpace(m.At + " " + strings.Join(days, ","))
}

// parseMorning reads what String has written. A value with a mistake is none, as with
// the other settings of the file.
func parseMorning(v string) Morning {
	at, days, _ := strings.Cut(strings.TrimSpace(v), " ")
	m := Morning{At: at}
	for day := range strings.SplitSeq(days, ",") {
		if day = strings.TrimSpace(day); day == "" {
			continue
		}
		n, err := strconv.Atoi(day)
		if err != nil {
			return Morning{}
		}
		m.Days = append(m.Days, time.Weekday(n))
	}
	if m.Validate() != nil {
		return Morning{}
	}
	return m
}
