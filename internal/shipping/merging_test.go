// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping_test

import (
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/shipping"
)

func withRules(r github.Rules) shipping.Source {
	return shipping.Source{Known: shipping.Known{State: github.State{Rules: r}}}
}

func TestAPullRequestThatMergesItself(t *testing.T) {
	t.Parallel()
	now, long := time.Now(), time.Now().Add(-10*time.Minute)
	passed := github.Checks{State: github.CheckPassed, Passed: 2}
	running := github.Checks{State: github.CheckRunning, Passed: 1, Running: 1}
	failed := github.Checks{State: github.CheckFailed, Failed: 1}
	for name, c := range map[string]struct {
		rules github.Rules
		pull  github.Pull
		want  github.MergeWay
	}{
		"the checks passed":                       {pull: github.Pull{Ready: true, Checks: passed}, want: github.MergeNow},
		"a check runs":                            {pull: github.Pull{Ready: true, Checks: running}},
		"a check failed that is not required":     {pull: github.Pull{Ready: true, Checks: failed}},
		"somebody asks for changes":               {pull: github.Pull{Ready: true, Checks: passed, Review: github.ReviewChanges}},
		"pushed just now, no check is known":      {pull: github.Pull{Ready: true, UpdatedAt: now}},
		"there are no checks":                     {pull: github.Pull{Ready: true, UpdatedAt: long}, want: github.MergeNow},
		"a rule is not met":                       {pull: github.Pull{Checks: passed}},
		"a rule is not met, and GitHub can wait":  {rules: github.Rules{Auto: true}, pull: github.Pull{Checks: running}, want: github.MergeWhenReady},
		"GitHub waits already":                    {rules: github.Rules{Auto: true}, pull: github.Pull{Checks: running, Auto: true}},
		"GitHub can wait, but a check failed":     {rules: github.Rules{Auto: true}, pull: github.Pull{Checks: failed}},
		"GitHub can wait, but changes are wanted": {rules: github.Rules{Auto: true}, pull: github.Pull{Checks: passed, Review: github.ReviewChanges}},
		"a queue":                         {rules: github.Rules{Queue: true}, pull: github.Pull{Ready: true, Checks: passed}, want: github.MergeQueued},
		"a queue, and a rule is not met":  {rules: github.Rules{Queue: true}, pull: github.Pull{Checks: passed}},
		"it does not fit onto the branch": {pull: github.Pull{Conflict: true, Checks: passed}},
	} {
		c.pull.State = github.PullOpen
		if got := withRules(c.rules).MergeItself(c.pull); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestOnePullRequestIsBroughtUpToDateAtATime(t *testing.T) {
	t.Parallel()
	behind := func(number int) github.Pull { return github.Pull{Number: number, State: github.PullOpen, Behind: true} }
	with := func(number int, change func(*github.Pull)) github.Pull {
		p := behind(number)
		change(&p)
		return p
	}
	current := func(change func(*github.Pull)) github.Pull {
		return with(9, func(p *github.Pull) { p.Behind = false; change(p) })
	}
	for name, c := range map[string]struct {
		rules github.Rules
		pulls []github.Pull
		want  int
	}{
		"none":                       {},
		"the first of several":       {pulls: []github.Pull{behind(1), behind(2)}, want: 1},
		"another one can be merged":  {pulls: []github.Pull{behind(1), current(func(p *github.Pull) { p.Ready = true })}},
		"the checks of another run":  {pulls: []github.Pull{behind(1), current(func(p *github.Pull) { p.Checks.Running = 1 })}},
		"another waits for a review": {pulls: []github.Pull{current(func(p *github.Pull) { p.Review = github.ReviewNeeded }), behind(1)}, want: 1},
		"the first has failed":       {pulls: []github.Pull{with(1, func(p *github.Pull) { p.Checks.Failed = 1 }), behind(2)}, want: 2},
		"the first is a draft":       {pulls: []github.Pull{with(1, func(p *github.Pull) { p.Draft = true }), behind(2)}, want: 2},
		"the first is in conflict":   {pulls: []github.Pull{with(1, func(p *github.Pull) { p.Conflict = true }), behind(2)}, want: 2},
		"the first was merged":       {pulls: []github.Pull{with(1, func(p *github.Pull) { p.State = github.PullMerged }), behind(2)}, want: 2},
		"a queue does it":            {rules: github.Rules{Queue: true}, pulls: []github.Pull{behind(1)}},
	} {
		got, ok := withRules(c.rules).ToUpdate(c.pulls)
		if got.Number != c.want || ok != (c.want != 0) {
			t.Errorf("%s: %d, %v, want %d", name, got.Number, ok, c.want)
		}
	}
}
