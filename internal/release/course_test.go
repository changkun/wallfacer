// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package release_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/release"
)

func TestTheKindOfACommitIsTheWordBeforeTheColon(t *testing.T) {
	for subject, want := range map[string]string{
		"feat: a chart":                       "feat",
		"Fix(board)!: the order of the cards": "fix",
		"internal/release: count the commits": "internal",
		"ui: the frame lies inside":           "ui",
		"Merge pull request #4 from a/b":      "",
		"Say what is wrong: nothing":          "",
		"see https://example.com":             "",
		"12:30 is the time":                   "",
	} {
		if got := release.KindOf(subject); got != want {
			t.Errorf("%q is of the kind %q, want %q", subject, got, want)
		}
	}
}

// some makes n commits of each kind that were made at a time.
func some(at time.Time, n map[string]int) (list []release.Commit) {
	for kind, times := range n {
		for range times {
			subject := "a change"
			if kind != "" {
				subject = kind + ": a change"
			}
			list = append(list, release.Commit{Subject: subject, At: at})
		}
	}
	return list
}

func TestRareKindsAreCountedTogether(t *testing.T) {
	now := time.Now()
	for _, c := range []struct {
		of   map[string]int
		want string
	}{
		{map[string]int{"fix": 3, "feat": 5}, "[{feat 5} {fix 3}]"},
		{map[string]int{"a": 6, "b": 5, "c": 4, "d": 3, "e": 2, "f": 1, "g": 1, "": 2}, "[{a 6} {b 5} {c 4} {d 3} {e 2} { 4}]"},
		{map[string]int{"fix": 2, "": 3}, "[{ 5}]"},
		{nil, "[{ 0}]"},
	} {
		if got := fmt.Sprint(release.Kinds(some(now, c.of))); got != c.want {
			t.Errorf("of %v: %s, want %s", c.of, got, c.want)
		}
	}
}

func TestTheCourseHasEachCommitInTheBarOfItsTime(t *testing.T) {
	now := time.Date(2026, 6, 17, 15, 30, 0, 0, time.Local)
	list := append(some(now.Add(-time.Hour), map[string]int{"fix": 2, "feat": 1}), some(now.AddDate(0, 0, -400), map[string]int{"fix": 1})...)
	course := release.CourseOf(list, now.AddDate(0, 0, -20), now, true)
	first, last := course.Bars[0], course.Bars[len(course.Bars)-1]
	if len(course.Bars) != 21 || fmt.Sprint(first.Commits, last.Commits) != "[1 0] [2 1]" || !last.At.Equal(time.Date(2026, 6, 17, 0, 0, 0, 0, time.Local)) {
		t.Errorf("%d days from %+v to %+v", len(course.Bars), first, last)
	}
	// Without a release only what came in that time counts.
	if recent := release.CourseOf(list, now.AddDate(0, 0, -20), now, false); fmt.Sprint(recent.Kinds) != "[{fix 2} {feat 1}]" {
		t.Errorf("lately came %v", recent.Kinds)
	}
	for since, most := range map[time.Duration]int{time.Minute: 2, 30 * time.Hour: 32, 8 * 24 * time.Hour: 34, 300 * 24 * time.Hour: 45, 3 * 365 * 24 * time.Hour: 38, 20 * 365 * 24 * time.Hour: 22} {
		if n := len(release.CourseOf(nil, now.Add(-since), now, true).Bars); n < 1 || n > most {
			t.Errorf("%v are drawn with %d bars", since, n)
		}
	}
	if early := release.CourseOf(list, now.Add(time.Hour*2), now, true); len(early.Bars) != 0 {
		t.Errorf("a release of tomorrow has the bars %+v", early.Bars)
	}
}

func TestTheNumberOfCommitsIsTrueWhereTheListIsCut(t *testing.T) {
	r := newRepo(t)
	r.git("tag", "v0.1.0")
	r.many(501)
	h := r.read(1)
	if len(h.Waiting) != 500 || h.WaitingTotal != 501 || h.Course.Kinds[0].Commits != 501 {
		t.Errorf("%d of %d wait, and %+v are drawn", len(h.Waiting), h.WaitingTotal, h.Course.Kinds)
	}
	r.git("tag", "v0.2.0")
	if rel := r.read(1).Releases[0]; len(rel.Commits) != 500 || rel.Total != 501 {
		t.Errorf("%s has %d of %d commits", rel.Tag, len(rel.Commits), rel.Total)
	}
	of := func(tag string, n int) int {
		t.Helper()
		list, err := release.Commits(t.Context(), r.dir, "main", tag, n)
		if err != nil {
			t.Fatal(err)
		}
		return len(list)
	}
	if got := fmt.Sprint(of("v0.2.0", 1000), of("v0.1.0", 1000), of("", 1000)); got != "501 1 0" {
		t.Errorf("v0.2.0, v0.1.0 and the branch have %s", got)
	}
	if _, err := release.Commits(t.Context(), r.dir, "main", "v9.0.0", 1); !errors.Is(err, release.ErrNoRelease) {
		t.Errorf("a release that is not there: %v", err)
	}
}
