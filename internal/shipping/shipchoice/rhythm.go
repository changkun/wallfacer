// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipchoice

import (
	"cmp"
	"time"
)

// A Rhythm says when releases are made without a person.
//
//ts:export ReleaseRhythm
type Rhythm string

// The rhythms of releases.
const (
	RhythmOff   Rhythm = "off"
	RhythmMerge Rhythm = "merge" // as soon as something new on the branch has passed its checks
	RhythmDay   Rhythm = "day"
	RhythmWeek  Rhythm = "week"
)

// between has the time between two releases.
var between = map[Rhythm]time.Duration{RhythmMerge: 0, RhythmDay: 24 * time.Hour, RhythmWeek: 7 * 24 * time.Hour}

// IsKnown reports whether r is one of the rhythms.
func (r Rhythm) IsKnown() bool {
	_, on := between[r]
	return on || r == RhythmOff
}

// Alone is what a person has chosen about releases that are made without them, and since when.
// The zero one makes none.
type Alone struct {
	Rhythm Rhythm    `json:"rhythm"`
	Since  time.Time `json:"since"`
}

// When returns the rhythm, which is off for the zero one.
func (a Alone) When() Rhythm { return cmp.Or(a.Rhythm, RhythmOff) }

// IsOn reports whether releases are made at all.
func (a Alone) IsOn() bool {
	_, on := between[a.Rhythm]
	return on
}

// IsDue reports whether it is time for a release when the last one was at last. The first one
// after the choice has to wait as long as each other one.
func (a Alone) IsDue(last, now time.Time) bool {
	from := last
	if a.Since.After(last) {
		from = a.Since
	}
	return a.IsOn() && now.Sub(from) >= between[a.Rhythm]
}
