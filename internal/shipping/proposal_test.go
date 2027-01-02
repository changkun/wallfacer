// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/release"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/testenv"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// The tests commit in repositories of their own.
func TestMain(m *testing.M) { os.Exit(testenv.RunIsolated(m)) }

func TestARepositoryProposesHowItShips(t *testing.T) {
	const byTag = "on:\n  push:\n    tags: ['v*']\n"
	here := shipchoice.Shipping{Land: shipchoice.LandHere, Release: shipchoice.ReleaseNone}
	released := release.History{Releases: []release.Release{{Tag: "v1.0.0"}}}
	branchOf := func(rules github.Rules, deployed int) shipping.Known {
		s := github.State{Rules: rules}
		for i := range 5 {
			hash := string(rune('a' + i))
			s.Commits = append(s.Commits, github.Commit{Hash: hash})
			if i < deployed {
				s.Deployments = append(s.Deployments, github.Deployment{Commit: hash}, github.Deployment{Commit: hash, Environment: "again"})
			}
		}
		return shipping.Known{State: s}
	}
	for name, c := range map[string]struct {
		workflow string
		history  release.History
		known    shipping.Known
		chosen   shipchoice.Shipping
		want     shipchoice.Shipping
		reasons  []shipping.Reason
	}{
		"nothing is found": {workflow: "on: [push, pull_request]\n", chosen: here, want: here},
		"version tags that start nothing": {
			workflow: "on: [push, pull_request]\n", history: released, chosen: here,
			want:    shipchoice.Shipping{Land: here.Land, Release: shipchoice.ReleaseTag},
			reasons: []shipping.Reason{shipping.BecauseTags},
		},
		"version tags where each commit is deployed": {
			history: released, known: branchOf(github.Rules{}, 3), chosen: here,
			want:    shipchoice.Shipping{Land: here.Land, Release: shipchoice.ReleaseLanding},
			reasons: []shipping.Reason{shipping.BecauseDeploys},
		},
		"version tags, and a release with every merge was chosen": {
			history: released,
			chosen:  shipchoice.Shipping{Land: here.Land, Release: shipchoice.ReleaseLanding}, want: shipchoice.Shipping{Land: here.Land, Release: shipchoice.ReleaseLanding},
		},
		"a tag, and pull requests only": {
			workflow: byTag, history: released, known: branchOf(github.Rules{Pull: true}, 0), chosen: here,
			want:    shipchoice.Shipping{Land: shipchoice.LandPull, Release: shipchoice.ReleaseTag},
			reasons: []shipping.Reason{shipping.BecausePullOnly, shipping.BecauseTags},
		},
		"a queue, and each commit is deployed": {
			known: branchOf(github.Rules{Pull: true, Queue: true}, 3), chosen: here,
			want:    shipchoice.Shipping{Land: shipchoice.LandPullAuto, Release: shipchoice.ReleaseLanding},
			reasons: []shipping.Reason{shipping.BecauseQueue, shipping.BecauseDeploys},
		},
		"few are deployed":        {known: branchOf(github.Rules{}, 2), chosen: here, want: here},
		"a workflow, never a tag": {workflow: byTag, chosen: here, want: here},
		"a workflow that is broken": {
			workflow: "on: {push: [", history: released, chosen: here,
			want:    shipchoice.Shipping{Land: here.Land, Release: shipchoice.ReleaseTag},
			reasons: []shipping.Reason{shipping.BecauseTags},
		},
	} {
		t.Run(name, func(t *testing.T) {
			folder := testrepo.New(t, "a.txt", "a")
			if c.workflow != "" {
				dir := filepath.Join(folder, ".github", "workflows")
				if err := os.MkdirAll(dir, 0o750); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "release.yml"), []byte(c.workflow), 0o600); err != nil {
					t.Fatal(err)
				}
				for _, args := range [][]string{{"add", "."}, {"commit", "-qm", "workflow"}} {
					if out, err := exec.Command("git", append([]string{"-C", folder}, args...)...).CombinedOutput(); err != nil {
						t.Fatalf("git %v: %v\n%s", args, err, out)
					}
				}
			}
			s := shipping.Source{Folder: folder, Name: "tally", Sent: "main", History: c.history, Known: c.known}
			got, differs := s.Propose(t.Context(), computer.New(), c.chosen)
			if differs != (c.want != c.chosen) || got.Shipping != c.want || !slices.Equal(got.Reasons, c.reasons) {
				t.Errorf("proposed %+v (%v), want %+v because of %v", got, differs, c.want, c.reasons)
			}
			// Once it is taken there is nothing more to propose.
			if again, differs := s.Propose(t.Context(), computer.New(), got.Shipping); differs {
				t.Errorf("proposed again: %+v", again)
			}
		})
	}
}
