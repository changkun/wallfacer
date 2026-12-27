// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"fmt"
	"maps"
	"slices"
	"time"
)

// A Merge is one time that work of a task has landed. It is never changed once it
// is stored.
//
//ts:export
type Merge struct {
	At time.Time `json:"at"`
	// Commits and Bases are, by folder, the last commit of the work and the one
	// that it was put on.
	Commits map[string]string `json:"commits,omitempty"`
	Bases   map[string]string `json:"bases,omitempty"`
	// Pulls are, by folder, the pull requests that it went through.
	Pulls map[string]PullRef `json:"pulls,omitempty"`
}

// HasLanded reports whether work of the task is on its branch: it is done, or was
// and goes on. That stays so when the further work is given up.
func (t *Task) HasLanded() bool { return t.Status == TaskStatusDone || len(t.Merges) > 0 }

// LandedCommits returns the last commit of the task on its branch, by folder.
func (t *Task) LandedCommits() map[string]string {
	landed := map[string]string{}
	for _, m := range t.Merges {
		maps.Copy(landed, m.Commits)
	}
	maps.Copy(landed, t.CommitHashes)
	return landed
}

// Landings returns each time that work of the task has landed, the first one first.
// It has one more than Merges while a landing is not over yet, and for a task that was
// done before they were stored.
func (t *Task) Landings() []Merge {
	last := Merge{At: t.UpdatedAt, Commits: map[string]string{}, Bases: map[string]string{}, Pulls: t.Pulls}
	for folder, commit := range t.CommitHashes {
		if !slices.ContainsFunc(t.Merges, func(m Merge) bool { return m.Commits[folder] == commit }) {
			last.Commits[folder], last.Bases[folder] = commit, t.BaseCommitHashes[folder]
		}
	}
	if len(last.Commits) == 0 {
		return slices.Clone(t.Merges)
	}
	return append(slices.Clone(t.Merges), last)
}

// keepMerge adds the work that has landed to the merges. A folder that got nothing
// new this time keeps what it got before.
func (t *Task) keepMerge(at time.Time) {
	if len(t.CommitHashes) > 0 {
		t.Merges = append(t.Merges, Merge{
			At: at, Commits: maps.Clone(t.CommitHashes), Bases: maps.Clone(t.BaseCommitHashes), Pulls: maps.Clone(t.Pulls),
		})
	}
	for _, m := range slices.Backward(t.Merges) {
		for folder, commit := range m.Commits {
			if t.CommitHashes[folder] != "" {
				continue
			}
			if t.CommitHashes == nil {
				t.CommitHashes = map[string]string{}
			}
			if t.BaseCommitHashes == nil {
				t.BaseCommitHashes = map[string]string{}
			}
			t.CommitHashes[folder], t.BaseCommitHashes[folder] = commit, m.Bases[folder]
		}
	}
}

// beginAgain prepares a task that is done for more work. Its worktree and its
// branch are gone. The new branch has a name of its own, because the host may know
// the old one by a pull request that is merged.
func (t *Task) beginAgain() {
	if len(t.Merges) == 0 {
		t.keepMerge(t.UpdatedAt) // it was done before the merges were stored
	}
	t.Archived = false
	t.WorktreePaths, t.CommitHashes, t.BaseCommitHashes, t.Pulls = nil, nil, nil, nil
	t.Exceptions = nil // they were for the work that has landed
	t.IssueOutcome = nil
	t.BranchName = fmt.Sprintf("task/%s-%d", t.ID.String()[:8], len(t.Merges)+1)
}
