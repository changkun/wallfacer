// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping

import (
	"context"
	"strings"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/store"
)

// Closing returns the line with which GitHub closes the issue that a task is for, once the
// line is on a branch of the repository in folder, or "". An issue of another tracker has no
// such line. GitHub looks at the default branch only. Work in another repository leaves the
// issue open, because its line would name a repository that not everybody who reads it may
// know.
func Closing(ctx context.Context, task *store.Task, repo github.Repo, folder, branch string) string {
	about := task.About
	if about.KeptIn() != store.TrackerGitHub || !about.Closes || !strings.EqualFold(about.Source, repo.String()) || branch != BranchOf(ctx, folder) {
		return ""
	}
	return "Closes " + about.Source + "#" + about.ID
}

// IsOnDefaultBranches reports whether others have all the work of a task that has landed, on
// the default branch of each repository. An issue whose tracker does not read the commits is
// closed then. Work that has landed on another branch leaves it open for good, as on GitHub,
// and so does a repository without a remote. What git cannot answer counts as not yet.
func IsOnDefaultBranches(ctx context.Context, task *store.Task) bool {
	landed := task.LandedCommits()
	for folder, commit := range landed {
		branch := BranchOf(ctx, folder)
		if gitbranch.Upstream(ctx, folder, task.Targets[folder]) != branch || !isAncestor(ctx, folder, commit, gitbranch.Remote(branch)) {
			return false
		}
	}
	return len(landed) > 0
}
