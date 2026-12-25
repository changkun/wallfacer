// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping

import (
	"latere.ai/x/pkg/gitutil"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/github"
)

// GitHub is a connection that also knows which repository a folder comes from.
type GitHub struct{ *github.Connection }

// RepoOf returns the repository that a folder comes from. It is false for a folder
// that comes from somewhere else, or is no repository.
func (g GitHub) RepoOf(folder string) (github.Repo, bool) {
	if !gitutil.IsGitRepo(folder) {
		return github.Repo{}, false
	}
	return g.Repo(coordinator.RepoKey(folder))
}
