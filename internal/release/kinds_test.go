// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package release_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/place/computer"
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

func TestASentenceIsWithoutTheWordForItsKind(t *testing.T) {
	for subject, want := range map[string]string{
		"fix(cli): count the empty lines": "Count the empty lines",
		"Feat!:  über alles":              "Über alles",
		"ui: the frame lies inside":       "ui: the frame lies inside",
		"docs/guide: a table":             "docs/guide: a table",
		"Count the empty lines":           "Count the empty lines",
	} {
		if got := release.Sentence(subject); got != want {
			t.Errorf("%q says %q, want %q", subject, got, want)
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
		{map[string]int{"a": 6, "b": 5, "c": 4, "d": 3, "e": 2, "f": 1, "g": 1, "": 2}, "[{a 6} {b 5} {c 4} {d 3} { 6}]"},
		{map[string]int{"fix": 2, "": 3}, "[{ 5}]"},
		{nil, "[{ 0}]"},
	} {
		if got := fmt.Sprint(release.Kinds(some(now, c.of))); got != c.want {
			t.Errorf("of %v: %s, want %s", c.of, got, c.want)
		}
	}
}

func TestACommitThatBreaksSaysSo(t *testing.T) {
	for _, c := range []struct {
		subject, body string
		want          bool
	}{
		{"feat!: tokens expire", "", true},
		{"fix(api)!: the port is a number", "", true},
		{"feat: tokens expire", "A line.\n\nBREAKING CHANGE: sign in again.", true},
		{"feat: tokens expire", "No breaking change: old ones stay.", false},
		{"It works!: at last", "", false},
	} {
		if got := (release.Commit{Subject: c.subject, Body: c.body}).Breaks(); got != c.want {
			t.Errorf("%q breaks: %v", c.subject, got)
		}
	}
}

func TestTheNumberOfCommitsIsTrueWhereTheListIsCut(t *testing.T) {
	r := newRepo(t)
	r.git("tag", "v0.1.0")
	r.many(501)
	h := r.read(1)
	if len(h.Waiting) != 500 || h.WaitingTotal != 501 {
		t.Errorf("%d of %d wait", len(h.Waiting), h.WaitingTotal)
	}
	r.git("tag", "v0.2.0")
	if rel := r.read(1).Releases[0]; len(rel.Commits) != 500 || rel.Total != 501 {
		t.Errorf("%s has %d of %d commits", rel.Tag, len(rel.Commits), rel.Total)
	}
	of := func(tag string) int {
		t.Helper()
		came, err := release.Range(t.Context(), computer.New(), r.dir, "main", tag)
		if err != nil {
			t.Fatal(err)
		}
		list, err := release.Log(t.Context(), computer.New().Repository(r.dir), came, 1000)
		if err != nil {
			t.Fatal(err)
		}
		return len(list)
	}
	if got := fmt.Sprint(of("v0.2.0"), of("v0.1.0"), of("")); got != "501 1 0" {
		t.Errorf("v0.2.0, v0.1.0 and the branch have %s", got)
	}
	if _, err := release.Range(t.Context(), computer.New(), r.dir, "main", "v9.0.0"); !errors.Is(err, release.ErrNoRelease) {
		t.Errorf("a release that is not there: %v", err)
	}
}

func TestReleasesGoOnWhereTheHistoryEnds(t *testing.T) {
	r := newRepo(t)
	r.git("tag", "v0.1.0")
	for _, tag := range []string{"v0.2.0", "v0.3.0", "v0.4.0"} {
		r.commit("for " + tag)
		r.git("tag", tag)
	}
	h, err := release.Read(t.Context(), computer.New(), r.dir, "main", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Releases) != 1 || h.ReleasesTotal != 4 {
		t.Errorf("%d of %d releases are there", len(h.Releases), h.ReleasesTotal)
	}
	older := func(tag string) (tags []string) {
		t.Helper()
		list, err := release.Older(t.Context(), computer.New(), r.dir, "main", tag, 2)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range list {
			tags = append(tags, r.Tag+" "+r.Commits[0].Subject)
		}
		return tags
	}
	if got := older("v0.4.0"); !slices.Equal(got, []string{"v0.3.0 for v0.3.0", "v0.2.0 for v0.2.0"}) {
		t.Errorf("before v0.4.0 came %q", got)
	}
	if got := append(older("v0.2.0"), older("v0.1.0")...); !slices.Equal(got, []string{"v0.1.0 init"}) {
		t.Errorf("the first one is %q", got)
	}
	if _, err := release.Older(t.Context(), computer.New(), r.dir, "main", "v9.0.0", 2); !errors.Is(err, release.ErrNoRelease) {
		t.Errorf("before a release that is not there: %v", err)
	}
}

// What a merge has brought is listed with it, whenever it was written, and a list that is cut
// begins the same way.
func TestLogKeepsWhatAMergeBroughtTogether(t *testing.T) {
	r := newRepo(t)
	r.git("checkout", "-q", "-b", "side")
	r.commit("side 1")
	r.commit("side 2")
	r.git("checkout", "-q", "main")
	r.commit("main 1")
	r.commit("main 2")
	r.git("merge", "-q", "--no-ff", "-m", "both", "side")
	r.commit("main 3\n\nIt has a text.")
	log := func(most int) (subjects []string) {
		t.Helper()
		list, err := release.Log(t.Context(), computer.New().Repository(r.dir), place.Range{To: "main"}, most)
		if err != nil {
			t.Fatal(err)
		}
		if list[0].Body != "It has a text." || len(list[1].Parents) != 2 {
			t.Errorf("the list begins with %+v", list[:2])
		}
		for _, c := range list {
			subjects = append(subjects, c.Subject)
		}
		return subjects
	}
	all := []string{"main 3", "both", "side 2", "side 1", "main 2", "main 1", "init"}
	for _, most := range []int{100, 7, 4, 3} {
		if got := log(most); !slices.Equal(got, all[:min(most, 7)]) {
			t.Errorf("the first %d are %q", most, got)
		}
	}
}
