// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer

import (
	"context"
	"fmt"
	"strings"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitchanges"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// Pending implements [place.Landing]. It stages everything.
func (c workingCopy) Pending(ctx context.Context) (string, error) {
	const all = "--ignore-submodules=none"
	changed, err := gitchanges.Any(ctx, c.at.Dir, all) // first, because most work is committed by its agent
	if err != nil {
		return "", c.failed("git status", err, "")
	}
	if !changed {
		return "", nil
	}
	git := func(args ...string) (string, error) {
		out, err := cmdexec.Git(c.at.Dir, args...).WithContext(ctx).Combined()
		if err != nil {
			return "", c.failed("git "+args[0], err, out)
		}
		return out, nil
	}
	if err := gitchanges.Stage(c.at.Dir, git); err != nil {
		return "", err
	}
	// It is empty for a change such as other ends of the lines, which are not in a commit.
	stat, err := cmdexec.Git(c.at.Dir, "diff", "--cached", "--stat", all).WithContext(ctx).Output()
	if err != nil {
		return "", c.failed("git diff", err, "")
	}
	return stat, nil
}

// Save implements [place.Landing].
func (c workingCopy) Save(ctx context.Context, message string, hooks bool) error {
	from := c.at.Dir
	if c.Plain() { // which has a made-up name, in case that the person has none
		from = c.at.Folder
	}
	args := append(workcopy.Identity(ctx, from), "commit", "-m", message)
	if !hooks {
		args = append(args, "--no-verify")
	}
	if out, err := cmdexec.Git(c.at.Dir, args...).WithContext(ctx).Combined(); err != nil {
		return &place.Refused{Output: strings.TrimSpace(out), Err: c.failed("git commit", err, out)}
	}
	return nil
}

// failed is a command of git that failed in a copy, with what it has printed. The person knows the copy
// by the name of their folder.
func (c workingCopy) failed(command string, err error, output string) error {
	if output = strings.TrimSpace(output); output != "" {
		return fmt.Errorf("%s in %s: %w: %s", command, c.at.Folder, err, output)
	}
	return fmt.Errorf("%s in %s: %w", command, c.at.Folder, err)
}

// ReturnTo implements [place.Landing].
func (c workingCopy) ReturnTo(ctx context.Context, branch string) error {
	if c.Plain() {
		return nil
	}
	if current, err := gitref.Branch(ctx, c.at.Dir); err == nil && current == branch {
		return nil
	}
	if err := cmdexec.Git(c.at.Dir, "merge-base", "--is-ancestor", branch, "HEAD").WithContext(ctx).Run(); err != nil {
		return fmt.Errorf("%w: %s in %s", place.ErrLeftBranch, branch, c.at.Folder)
	}
	if out, err := cmdexec.Git(c.at.Dir, "checkout", "-B", branch).WithContext(ctx).Combined(); err != nil {
		return c.failed("git checkout -B "+branch, err, out)
	}
	return nil
}

// Abandon implements [place.Landing].
func (c workingCopy) Abandon(ctx context.Context) error { return gitbranch.Abandon(ctx, c.at.Dir) }

// Author implements [place.Landing].
func (c workingCopy) Author(ctx context.Context) string { return gitbranch.Person(ctx, c.at.Dir) }

// Messages implements [place.Landing].
func (c workingCopy) Messages(ctx context.Context, base, published string) ([]string, error) {
	if c.Plain() {
		return nil, nil
	}
	others, err := c.others(ctx, base, published)
	if err != nil {
		return nil, err
	}
	return gitbranch.Messages(ctx, c.at.Dir, others)
}

// Reword implements [place.Landing].
func (c workingCopy) Reword(ctx context.Context, base, published string, messages []string) (string, error) {
	if c.Plain() {
		return gitref.Tip(ctx, c.at.Dir, "HEAD")
	}
	others, err := c.others(ctx, base, published)
	if err != nil {
		return "", err
	}
	if err := gitbranch.Reword(ctx, c.at.Dir, others, messages); err != nil {
		return "", err
	}
	return c.Deliver(ctx)
}

// others returns the commits whose history others have: the base, and the branch of this name at the
// remote when it is there.
func (c workingCopy) others(ctx context.Context, base, published string) ([]string, error) {
	others := []string{base}
	if published == "" {
		return others, nil
	}
	tip, err := gitref.Tip(ctx, c.at.Folder, gitbranch.Remote(published))
	if tip != "" {
		others = append(others, tip)
	}
	return others, err
}
