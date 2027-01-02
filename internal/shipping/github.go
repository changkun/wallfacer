// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping

import (
	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/place"
)

// GitHub is a connection that also knows which repository a folder comes from.
type GitHub struct {
	*github.Connection
	Code place.Place
}

// RepoOf returns the repository that a folder comes from. It is false for a folder
// that comes from somewhere else, or is no repository.
func (g GitHub) RepoOf(folder string) (github.Repo, bool) {
	return g.Repo(coordinator.RepoKey(g.Code.Repository(folder)))
}
