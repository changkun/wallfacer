// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package pullreview

import (
	"context"
	"fmt"
	"strings"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/codebase"
	"latere.ai/x/wallfacer/internal/pkg/gitpatch"
)

// A Change is what the commits of a pull request do to a repository, which has them.
type Change struct {
	folder string
	head   string // the last of them
	since  string // the commit of the target that they begin at
	target string // the last commit of the target
}

// Between returns the change from the target of a pull request to its last commit.
func Between(ctx context.Context, folder, target, head string) (Change, error) {
	c := Change{folder: folder, head: head, target: target}
	since, err := c.git(ctx, "merge-base", target, head)
	if err != nil {
		return Change{}, fmt.Errorf("find where the pull request begins: %w", err)
	}
	c.since = strings.TrimSpace(string(since))
	return c, nil
}

func (c Change) git(ctx context.Context, args ...string) ([]byte, error) {
	return cmdexec.Git(c.folder, args...).WithContext(ctx).OutputBytes()
}

// Patch returns the change as git writes it.
func (c Change) Patch(ctx context.Context) (string, error) {
	out, err := c.git(ctx, gitpatch.Args("diff", c.since, c.head, "--")...)
	if err != nil {
		return "", fmt.Errorf("read the change: %w", err)
	}
	return strings.ToValidUTF8(string(out), "\uFFFD"), nil
}

// after is the repository as the pull request leaves it.
func (c Change) after() codebase.Tree { return codebase.Tree{Folder: c.folder, Commit: c.head} }

// rules returns what the repository asks of those who change it, as the target has it. What
// the pull request writes there is only a change like any other.
func (c Change) rules(ctx context.Context) string {
	return codebase.Tree{Folder: c.folder, Commit: c.target}.Rules(ctx)
}
