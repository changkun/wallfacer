// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping_test

import (
	"errors"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/record"
	"latere.ai/x/wallfacer/internal/release"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
)

// waits is a repository in which commits with these subjects came after a version, the newest
// first, as c1, c2 and so on.
func waits(version string, subjects ...string) shipping.Source {
	var line string
	for i := range subjects {
		line += " c" + string(rune('1'+i))
	}
	s := shipping.Source{Tags: true, Sent: "c1", History: release.History{Waiting: commits(line), WaitingTotal: len(subjects)}}
	for i, subject := range subjects {
		s.History.Waiting[i].Subject = subject
	}
	if version != "" {
		s.History.Releases = []release.Release{{Tag: version, Commit: "c0"}}
	}
	return s
}

func TestAReleaseHasTheVersionOfWhatCame(t *testing.T) {
	for _, c := range []struct {
		after, commit string
		subjects      []string
		want          string
	}{
		{"v0.7.0", "c1", []string{"fix: count the empty lines", "docs: a table"}, "v0.7.1"},
		{"v0.7.0", "c1", []string{"Count the empty lines"}, "v0.7.1"},
		{"v0.7.0", "c1", []string{"fix!: drop the old format"}, "v0.8.0"},
		{"v2.7.0", "c1", []string{"fix: a", "feat(list): sort by date"}, "v2.8.0"},
		{"v2.7.0", "c1", []string{"feat: a", "fix!: drop the old format"}, "v3.0.0"},
		{"app-2.7.0", "c1", []string{"feature: a"}, "app-2.8.0"},
		{"v2.7.0", "c2", []string{"feat: is not in it", "fix: a"}, "v2.7.1"},
		{"", "c1", []string{"feat: a"}, ""}, // how the first one looks is for the person
	} {
		draft, err := waits(c.after, c.subjects...).Draft(c.commit, nil)
		if err != nil || draft.Version != c.want {
			t.Errorf("%s with %q after %s is %q, want %q (%v)", c.commit, c.subjects, c.after, draft.Version, c.want, err)
		}
	}
}

func TestTheNotesOfAReleaseAreForItsUsers(t *testing.T) {
	device := task("Sign in with a device code")
	twice := []shipping.Work{{Task: device, Base: "c3", Tip: "c2"}, {Task: device, Base: "c5", Tip: "c4"}}
	source := waits("v1.0.0", "chore: update the Go toolchain", "ci: the first half", "fix(cli): count the empty lines", "test: the second half", "app: a sentence of its own")
	for _, c := range []struct {
		commit string
		work   []shipping.Work
		want   string
	}{
		{"c1", twice, "- Sign in with a device code\n- Count the empty lines\n- app: a sentence of its own"},
		{"c3", nil, "- Count the empty lines\n- app: a sentence of its own"},
	} {
		if draft, err := source.Draft(c.commit, c.work); err != nil || draft.Notes != c.want {
			t.Errorf("the notes of %s are\n%s\nwant\n%s\n(%v)", c.commit, draft.Notes, c.want, err)
		}
	}
	accepted := waits("v1.0.0", "chore: a", "chore: b")
	accepted.History.Waiting[1].Body = record.Entry{Task: "5b1c9a52", Title: "Months", By: "Anna"}.String()
	if draft, err := accepted.Draft("c1", nil); err != nil || draft.Notes != "- Months" {
		t.Errorf("the work of another computer is noted as %q (%v)", draft.Notes, err)
	}
	if draft, err := waits("v1.0.0", "chore: a", "docs: b").Draft("c1", nil); err != nil || draft.Notes != "- A\n- B" {
		t.Errorf("a release of nothing else has the notes %q (%v)", draft.Notes, err)
	}
	if _, err := source.Draft("c0", nil); !errors.Is(err, shipping.ErrNotWaiting) {
		t.Errorf("a commit that is released has a draft: %v", err)
	}
}

// A release without a person is the one that the dialog would have offered.
func TestWhatIsDueIsWhatAPersonBeginsWith(t *testing.T) {
	source := waits("v1.0.0", "feat: sort by date", "docs: a table")
	commit, due := source.DueRelease(shipchoice.Alone{Rhythm: shipchoice.RhythmDay}, nil, time.Now())
	offered, err := source.Draft(commit, nil)
	if want := (shipping.ReleaseDraft{Version: "v1.1.0", Notes: "- Sort by date"}); commit != "c1" || due != want || offered != want || err != nil {
		t.Errorf("%s is due as %+v and offered as %+v, want %+v (%v)", commit, due, offered, want, err)
	}
}
