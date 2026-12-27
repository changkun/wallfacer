// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping

import (
	"strings"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/issues"
	"latere.ai/x/wallfacer/internal/store"
)

// Closing returns the line with which GitHub closes the issue that a task is for, once the
// line is on a branch of the repository in folder, or "". GitHub looks at the default branch
// only. Work in another repository leaves the issue open, because its line would name a
// repository that not everybody who reads it may know.
func Closing(task *store.Task, repo github.Repo, folder, branch string) string {
	about := task.About
	if about == nil || about.Kind != store.AboutIssue || !about.Closes || !strings.EqualFold(about.Source, repo.String()) || branch != BranchOf(folder) {
		return ""
	}
	return "Closes " + about.Source + "#" + about.ID
}

// ForIssue returns what a task for an issue is about.
func ForIssue(issue issues.Text) store.About {
	return store.About{Kind: store.AboutIssue, Source: issue.Source, ID: issue.ID, Title: issue.Title, URL: issue.URL}
}
