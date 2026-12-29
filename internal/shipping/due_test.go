// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping_test

import (
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/release"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
)

func TestDueRelease(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	ago := func(hours int) time.Time { return now.Add(-time.Duration(hours) * time.Hour) }
	const week = 7 * 24
	// v1.0.0 is a week and an hour old, "a" came five hours ago and has passed, and "b" is running.
	usual := func() shipping.Source {
		return shipping.Source{
			Tags: true, OnHost: true, Sent: "b",
			History: release.History{
				Waiting:  []release.Commit{{Hash: "b", Parents: []string{"a"}, At: ago(1)}, {Hash: "a", At: ago(5)}},
				Releases: []release.Release{{Tag: "v1.0.0", Commit: "0", At: ago(week + 1)}},
				Next:     []string{"v1.0.1", "v1.1.0", "v2.0.0"},
			},
			Known: shipping.Known{State: github.State{Commits: []github.Commit{
				{Hash: "b", Checks: github.Checks{State: github.CheckRunning}}, {Hash: "a", Checks: github.Checks{State: github.CheckPassed}},
			}}},
		}
	}
	releasedAgo := func(hours int) func(*shipping.Source) {
		return func(s *shipping.Source) { s.History.Releases[0].At = ago(hours) }
	}
	for name, c := range map[string]struct {
		when  shipchoice.Rhythm
		since time.Time
		but   func(*shipping.Source)
		want  string
	}{
		"nothing is chosen":                    {},
		"off":                                  {when: shipchoice.RhythmOff},
		"a merge after the choice":             {when: shipchoice.RhythmMerge, since: ago(6), want: "a v1.0.1"},
		"what waited before the choice":        {when: shipchoice.RhythmMerge, since: ago(4)},
		"daily":                                {when: shipchoice.RhythmDay, since: ago(24), want: "a v1.0.1"},
		"daily, chosen today":                  {when: shipchoice.RhythmDay, since: ago(23)},
		"daily, released today":                {when: shipchoice.RhythmDay, since: ago(48), but: releasedAgo(23)},
		"weekly":                               {when: shipchoice.RhythmWeek, since: ago(week), want: "a v1.0.1"},
		"weekly, released by hand on the way":  {when: shipchoice.RhythmWeek, since: ago(week), but: releasedAgo(week - 1)},
		"no tag makes a release":               {when: shipchoice.RhythmDay, but: func(s *shipping.Source) { s.Tags = false }},
		"the repository cannot be read":        {when: shipchoice.RhythmDay, but: func(s *shipping.Source) { s.Unread = true }},
		"releases are left to the owners":      {when: shipchoice.RhythmDay, but: func(s *shipping.Source) { s.ByOwners = shipping.WithReason }},
		"the host does not say how it is":      {when: shipchoice.RhythmDay, but: func(s *shipping.Source) { s.Known.Err = github.ErrUnauthorized }},
		"there was no release yet":             {when: shipchoice.RhythmDay, but: func(s *shipping.Source) { s.History.Releases, s.History.Next = nil, nil }},
		"the branch fails after what passed":   {when: shipchoice.RhythmDay, but: func(s *shipping.Source) { s.Known.State.Commits[0].Checks.State = github.CheckFailed }},
		"nothing has passed":                   {when: shipchoice.RhythmDay, but: func(s *shipping.Source) { s.Known.State.Commits[1].Checks.State = github.CheckRunning }},
		"nothing is checked there":             {when: shipchoice.RhythmDay, but: func(s *shipping.Source) { s.Known = shipping.Known{} }, want: "b v1.0.1"},
		"nothing waits":                        {when: shipchoice.RhythmDay, but: func(s *shipping.Source) { s.History.Waiting = nil }},
		"what is new after the choice is late": {when: shipchoice.RhythmMerge, since: ago(2)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := usual()
			if c.but != nil {
				c.but(&s)
			}
			commit, draft := s.DueRelease(shipchoice.Alone{Rhythm: c.when, Since: c.since}, nil, now)
			if got := commit + " " + draft.Version; got != c.want && (commit != "" || c.want != "") {
				t.Errorf("%q is due, want %q", got, c.want)
			}
		})
	}
}
