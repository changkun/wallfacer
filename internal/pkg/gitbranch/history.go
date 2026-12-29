// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitbranch

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/gitpast"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
)

// hashes returns the commits that some names are at now. A name that is at none is an error.
func hashes(ctx context.Context, dir string, names ...string) ([]string, error) {
	at := slices.Clone(names)
	for i, name := range names {
		if gitref.IsHash(name) {
			continue
		}
		commit, err := gitref.Tip(ctx, dir, name)
		if err != nil {
			return nil, err
		}
		if commit == "" {
			return nil, fmt.Errorf("%s has no commit at %s", dir, name)
		}
		at[i] = commit
	}
	return at, nil
}

// common returns the last commit that the first of some commits has in common with any of the
// others, or "" when there is none.
func common(ctx context.Context, dir string, commits []string) (string, error) {
	if slices.Contains(commits[1:], commits[0]) {
		return commits[0], nil
	}
	last, err := gitpast.Ask(ctx, dir, append([]string{"merge-base"}, commits...)...)
	return strings.TrimSpace(last), err
}
