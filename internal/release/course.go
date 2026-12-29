// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package release

import (
	"cmp"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

// A Course is how many commits came when, to be drawn as bars.
//
//ts:export CommitCourse
type Course struct {
	Bars []Bar `json:"bars"`
	// Kinds are those that the bars count, the most frequent first. There is only one, with an
	// empty name, where the subjects of the commits name no kinds.
	Kinds []KindCount `json:"kinds"`
}

// A Bar is the commits from its time up to that of the next bar.
//
//ts:export CommitBar
type Bar struct {
	At time.Time `json:"at"`
	// Commits has a number for each of the kinds of the course.
	Commits []int `json:"commits"`
}

// A KindCount is how many commits are of one kind.
//
//ts:export CommitKind
type KindCount struct {
	Name    string `json:"name"` // empty for all that are of no kind or of a rare one
	Commits int    `json:"commits"`
}

// A subject names its kind before a colon: "feat(board): …", "fix!: …", "board: …" or
// "internal/board: …".
var beforeColon = regexp.MustCompile(`^([\p{L}\d][\p{L}\d_.-]{0,23})(?:/[^\s:()]*)?(?:\([^()]*\))?!?: `)

// KindOf returns the kind that the subject of a commit names, or "". That is a word such as
// feat or fix, or the first part of a path.
func KindOf(subject string) string {
	m := beforeColon.FindStringSubmatch(subject)
	if m == nil {
		return ""
	}
	return strings.ToLower(m[1])
}

// mostKinds is how many colors a person tells apart in one drawing.
const mostKinds = 4

// Kinds counts the kinds of commits, the most frequent first and the rare ones together at
// the end. Where fewer than half of the commits name one, the few that do say nothing about
// the rest, and all are counted together.
func Kinds(commits []Commit) []KindCount {
	counted := map[string]int{}
	for _, c := range commits {
		counted[KindOf(c.Subject)]++
	}
	rest := counted[""]
	delete(counted, "")
	if 2*rest > len(commits) || len(counted) == 0 {
		return []KindCount{{Commits: len(commits)}}
	}
	kinds := make([]KindCount, 0, len(counted))
	for name, n := range counted {
		kinds = append(kinds, KindCount{name, n})
	}
	slices.SortFunc(kinds, func(a, b KindCount) int {
		return cmp.Or(cmp.Compare(b.Commits, a.Commits), cmp.Compare(a.Name, b.Name))
	})
	for _, k := range kinds[min(mostKinds, len(kinds)):] {
		rest += k.Commits
	}
	kinds = kinds[:min(mostKinds, len(kinds))]
	if rest > 0 {
		kinds = append(kinds, KindCount{Commits: rest})
	}
	return kinds
}

// CourseOf counts commits by when they came between two times. With older ones it counts
// what was written before since as well, as part of the first bar: a commit can be older than
// a release and have come onto the branch after it.
func CourseOf(commits []Commit, since, now time.Time, older bool) Course {
	if !older {
		commits = slices.DeleteFunc(slices.Clone(commits), func(c Commit) bool { return c.At.Before(since) })
	}
	course := Course{Bars: []Bar{}, Kinds: Kinds(commits)}
	place := map[string]int{}
	for i, k := range course.Kinds {
		place[k.Name] = i
	}
	for _, at := range bars(since, now) {
		course.Bars = append(course.Bars, Bar{At: at, Commits: make([]int, len(course.Kinds))})
	}
	if len(course.Bars) == 0 { // the clock is behind that of the one who made the release
		return course
	}
	for _, c := range commits {
		kind, named := place[KindOf(c.Subject)]
		if !named {
			kind = len(course.Kinds) - 1
		}
		// The first bar that begins after the commit follows on the one that it is in.
		after := sort.Search(len(course.Bars), func(i int) bool { return course.Bars[i].At.After(c.At) })
		course.Bars[max(after-1, 0)].Commits[kind]++
	}
	return course
}

// bars are the times that the bars between two times begin at: full hours, days, weeks,
// months or years, so many that the course is seen and each can be pressed.
func bars(since, now time.Time) []time.Time {
	const day = 24 * time.Hour
	since = since.Local()
	year, month, date := since.Date()
	hour, sinceMonday := since.Hour(), (int(since.Weekday())+6)%7
	local := func(year int, month time.Month, date, hour int) time.Time {
		return time.Date(year, month, date, hour, 0, 0, 0, time.Local)
	}
	var at func(n int) time.Time
	switch span := now.Sub(since); {
	case span <= 36*time.Hour:
		at = func(n int) time.Time { return local(year, month, date, hour+n) }
	case span <= 9*day:
		at = func(n int) time.Time { return local(year, month, date, hour/6*6+6*n) }
	case span <= 60*day:
		at = func(n int) time.Time { return local(year, month, date+n, 0) }
	case span <= 400*day:
		at = func(n int) time.Time { return local(year, month, date-sinceMonday+7*n, 0) }
	case span <= 4*365*day:
		at = func(n int) time.Time { return local(year, month+time.Month(n), 1, 0) }
	default:
		at = func(n int) time.Time { return local(year+n, time.January, 1, 0) }
	}
	var list []time.Time
	for n := 0; !at(n).After(now); n++ {
		// An hour that the clocks leave out in spring is the same as the next.
		if len(list) == 0 || at(n).After(list[len(list)-1]) {
			list = append(list, at(n))
		}
	}
	return list
}
