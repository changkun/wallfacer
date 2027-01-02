// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping_test

import (
	"testing"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

func TestIsOnDefaultBranches(t *testing.T) {
	t.Parallel()
	sent, alone := testrepo.New(t, "a.txt", "a\n"), testrepo.New(t, "b.txt", "b\n")
	testrepo.Publish(t, sent)
	pushed := testrepo.Tip(t, sent, "main")
	testrepo.Git(t, sent, "branch", "release")
	testrepo.Git(t, sent, "push", "-q", "-u", "origin", "release")
	testrepo.Commit(t, sent, "not pushed")
	for what, c := range map[string]struct {
		commits, targets map[string]string
		want             bool
	}{
		"work that others have":                 {map[string]string{sent: pushed}, map[string]string{sent: "main"}, true},
		"work that was not pushed":              {map[string]string{sent: testrepo.Tip(t, sent, "main")}, map[string]string{sent: "main"}, false},
		"work on another branch":                {map[string]string{sent: pushed}, map[string]string{sent: "release"}, false},
		"work in a repository without a remote": {map[string]string{alone: testrepo.Tip(t, alone, "main")}, map[string]string{alone: "main"}, false},
		"work of which a part has no remote": {
			map[string]string{sent: pushed, alone: testrepo.Tip(t, alone, "main")}, map[string]string{sent: "main", alone: "main"}, false,
		},
		"a task without work": {nil, nil, false},
	} {
		task := &store.Task{CommitHashes: c.commits, Targets: c.targets}
		if got := shipping.IsOnDefaultBranches(t.Context(), computer.New(), task); got != c.want {
			t.Errorf("%s is on the default branches: %t", what, got)
		}
	}
}

func TestClosing(t *testing.T) {
	t.Parallel()
	folder := testrepo.New(t, "a.txt", "a\n")
	testrepo.Publish(t, folder)
	repo := github.Repo{Owner: "octo", Name: "report"}
	task := &store.Task{About: &store.About{Kind: store.AboutIssue, Source: "Octo/Report", ID: "12", Closes: true}}
	for branch, want := range map[string]string{"main": "Closes Octo/Report#12", "release": ""} {
		if got := shipping.Closing(t.Context(), computer.New(), task, repo, folder, branch); got != want {
			t.Errorf("on %s the line is %q, want %q", branch, got, want)
		}
	}
}
