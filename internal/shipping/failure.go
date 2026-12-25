// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping

import (
	"slices"

	"latere.ai/x/wallfacer/internal/github"
)

// A Failure says where a branch began to fail its checks.
type Failure struct {
	// First is the oldest commit since the last pass whose checks failed.
	First string
	// Passed is the newest commit before it whose checks passed, or empty when
	// none is known.
	Passed string
	// Suspects are the commits that can be the reason, newest first: First, and
	// those between it and Passed. Their checks have no result, for example
	// because a newer push ended them.
	Suspects []string
	// Newest is the newest commit whose checks failed.
	Newest string
}

// Failing reports whether a branch fails, from its commits with the newest first.
// The newest result counts: while the checks of a repair run, the branch still
// fails.
func Failing(commits []github.Commit) (Failure, bool) {
	decided := func(c github.Commit) bool {
		return c.Checks.State == github.CheckPassed || c.Checks.State == github.CheckFailed
	}
	newest := slices.IndexFunc(commits, decided)
	if newest < 0 || commits[newest].Checks.State == github.CheckPassed {
		return Failure{}, false
	}
	f := Failure{Newest: commits[newest].Hash}
	for _, c := range commits[newest:] {
		if c.Checks.State == github.CheckPassed {
			f.Passed = c.Hash
			break
		}
		if c.Checks.State == github.CheckFailed {
			f.First, f.Suspects = c.Hash, nil
		}
		f.Suspects = append(f.Suspects, c.Hash)
	}
	if f.Passed == "" {
		// Everything older could be the reason as well.
		f.Suspects = []string{f.First}
	}
	return f, true
}

// Releasable returns the newest commit whose checks passed, or "" when there is
// none.
func Releasable(commits []github.Commit) string {
	for _, c := range commits {
		if c.Checks.State == github.CheckPassed {
			return c.Hash
		}
	}
	return ""
}
