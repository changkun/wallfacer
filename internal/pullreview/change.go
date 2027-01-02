// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package pullreview

import (
	"context"
	"fmt"

	"latere.ai/x/wallfacer/internal/codebase"
	"latere.ai/x/wallfacer/internal/place"
)

// A Change is what the commits of a pull request do to a repository, which has them.
type Change struct {
	repo   place.Committed
	head   string // the last of them
	since  string // the commit of the target that they begin at
	target string // the last commit of the target
}

// Between returns the change from the target of a pull request to its last commit.
func Between(ctx context.Context, repo place.Committed, target, head string) (Change, error) {
	since, err := repo.Fork(ctx, target, head)
	if err != nil {
		return Change{}, fmt.Errorf("find where the pull request begins: %w", err)
	}
	return Change{repo: repo, head: head, since: since, target: target}, nil
}

// Patch returns the change as git writes it.
func (c Change) Patch(ctx context.Context) (string, error) {
	patch, err := c.repo.Diff(ctx, c.since, c.head)
	if err != nil {
		return "", fmt.Errorf("read the change: %w", err)
	}
	return patch, nil
}

// after is the repository as the pull request leaves it.
func (c Change) after() codebase.Tree { return codebase.Tree{In: c.repo, Commit: c.head} }

// rules returns what the repository asks of those who change it, as the target has it. What
// the pull request writes there is only a change like any other.
func (c Change) rules(ctx context.Context) string {
	return codebase.Tree{In: c.repo, Commit: c.target}.Rules(ctx)
}
