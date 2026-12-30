// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitbranch

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitchanges"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/pkg/gitrun"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// A branch that others have must not lose a commit, or nobody could follow it and
// a push would have to overwrite it. The functions here only add to one. Like
// [Rebase] they want a worktree without uncommitted changes, and leave the branch
// as it was when there is a [Conflict].

// Merge brings a commit into the branch of worktree.
func Merge(ctx context.Context, worktree, commit, message string) error {
	return merge(ctx, worktree, commit, message, "--ff") // whatever the person has set
}

// Supersede makes a commit part of the branch and leaves the files as they are. It
// is for a commit that others have and that the branch has replaced.
func Supersede(ctx context.Context, worktree, commit, message string) error {
	return merge(ctx, worktree, commit, message, "--strategy=ours", "--no-ff")
}

func merge(ctx context.Context, worktree, commit, message string, how ...string) error {
	if has, err := Has(ctx, worktree, "HEAD", commit); err != nil || has {
		return err
	}
	args := append([]string{"-c", "merge.autoStash=false", "merge", "--quiet", "--no-verify", "-m", message}, how...)
	return whole(ctx, worktree, append(args, commit)...)
}

// OnlyMerged reports whether the files in dir have gone from one tree to another only because a
// commit came in that fitted, by a merge or by a rebase. before is the tree that they were, when
// the branch was at head, and after the one that they are now.
func OnlyMerged(ctx context.Context, dir, head, before, commit, after string) (bool, error) {
	was, err := git(ctx, dir, "-c", "user.name=Wallfacer", "-c", "user.email=wallfacer@localhost",
		"commit-tree", "--no-gpg-sign", before, "-p", head, "-m", "wallfacer: files before a merge")
	if err != nil {
		return false, err
	}
	merged, err := cmdexec.Git(dir, "merge-tree", "--write-tree", strings.TrimSpace(was), commit).WithContext(ctx).Output()
	if gitrun.SaidNo(ctx, err) {
		return false, nil // there are conflicts
	}
	if err != nil {
		return false, fmt.Errorf("merge %s into earlier files of %s: %w", commit, dir, err)
	}
	return merged == after, nil
}

// Besides returns the files that somebody who has brought two commits together has changed where
// git itself would have known what to do: those in which now is not what git makes of the two, but
// for the files in which they conflict.
func Besides(ctx context.Context, dir, one, other, now string) ([]string, error) {
	out, err := cmdexec.Git(dir, "merge-tree", "--write-tree", "--name-only", "--no-messages", "-z", one, other).WithContext(ctx).OutputBytes()
	if err != nil && !gitrun.SaidNo(ctx, err) { // no: there are conflicts
		return nil, fmt.Errorf("merge %s and %s in %s: %w", one, other, dir, err)
	}
	made := names(out)
	if len(made) == 0 {
		return nil, fmt.Errorf("merge %s and %s in %s: git named no tree", one, other, dir)
	}
	changed, err := gitchanges.Between(ctx, dir, made[0], now)
	return slices.DeleteFunc(changed, func(file string) bool { return slices.Contains(made[1:], file) }), err
}

// Markers returns the files that got markers of a conflict between two commits.
func Markers(ctx context.Context, dir, from, to string) ([]string, error) {
	out, err := cmdexec.Git(dir, "diff", "--check", "--no-color", "--no-ext-diff", from, to, "--").WithContext(ctx).Output()
	if err != nil && out == "" {
		return nil, fmt.Errorf("look for markers of a conflict in %s: %w", dir, err)
	}
	var found []string
	for line := range strings.Lines(out) {
		at, is := strings.CutSuffix(strings.TrimSpace(line), ": leftover conflict marker")
		if end := strings.LastIndex(at, ":"); is && end > 0 && !slices.Contains(found, at[:end]) {
			found = append(found, at[:end])
		}
	}
	if len(found) == 0 {
		return nil, nil
	}
	// A row of equals signs alone is one for git, too, but also what underlines a heading.
	args := append([]string{"grep", "-l", "-z", "-E", "^(<<<<<<<|>>>>>>>)( |$)", to, "--"}, found...)
	marked, err := cmdexec.Git(dir, args...).WithContext(ctx).OutputBytes()
	if err != nil && !gitrun.SaidNo(ctx, err) {
		return nil, fmt.Errorf("look for markers of a conflict in %s: %w", dir, err)
	}
	files := names(marked)
	for i := range files {
		files[i] = strings.TrimPrefix(files[i], to+":")
	}
	return files, nil
}

// Continue puts the commits that the branch of worktree has after the commit done
// on top of the commit onto. That one has the work up to done in another form,
// such as one squashed commit, so it cannot simply be merged: the changes that both
// have would conflict. The branch keeps done, and with it all that others have.
func Continue(ctx context.Context, worktree, done, onto string) error {
	args := append(workcopy.Identity(ctx, worktree), "commit-tree", onto+"^{tree}", "-p", done, "-p", onto, "-m", "Merge the work that has landed")
	joint, err := git(ctx, worktree, args...)
	if err != nil {
		return err
	}
	return rebase(ctx, worktree, "--onto", strings.TrimSpace(joint), done)
}

// Before returns the commit that a branch was at before work with the last commit
// head was merged into it as the commit merged. A host does that with a merge
// commit, with one commit for all, or by putting each of them on the branch again.
func Before(ctx context.Context, dir, merged, head string) (string, error) {
	parents, err := cmdexec.Git(dir, "rev-list", "--parents", "--max-count=1", merged, "--").WithContext(ctx).Output()
	if err != nil {
		return "", fmt.Errorf("read the commit %s in %s: %w", merged, dir, err)
	}
	if len(strings.Fields(parents)) != 2 {
		return first(ctx, dir, merged, 1)
	}
	again, err := cmdexec.Git(dir, "cherry", merged, head).WithContext(ctx).Output()
	if err != nil {
		return "", fmt.Errorf("compare %s with %s in %s: %w", merged, head, dir, err)
	}
	steps := lines(again)
	for _, line := range steps {
		if !strings.HasPrefix(line, "-") { // it is only there as a part of another one
			return first(ctx, dir, merged, 1)
		}
	}
	return first(ctx, dir, merged, max(1, len(steps)))
}

// first goes back a number of commits along the branch.
func first(ctx context.Context, dir, commit string, back int) (string, error) {
	return gitref.Tip(ctx, dir, fmt.Sprintf("%s~%d", commit, back))
}
