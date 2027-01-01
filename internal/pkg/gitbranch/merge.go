// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitbranch

import (
	"context"
	"fmt"
	"maps"
	"regexp"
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

// Git writes lines around the two sides of a conflict. A row of equals signs is one of them, too,
// but it is also what underlines a heading, so it does not count here.
const marker = "^(<<<<<<<|>>>>>>>)( |$)"

// named matches the marker at the end of a conflict when git has written it: it names the commit that
// did not fit.
var named = regexp.MustCompile(`^>>>>>>> (?:parent of )?([0-9a-f]{7,64})\b`)

// Markers returns the files of the commit now with a marker of a conflict that none of its sides
// has: what somebody has left of it. A file that is about conflicts has had its markers before.
func Markers(ctx context.Context, dir, now string, sides ...string) ([]string, error) {
	var left []string
	for i, side := range sides {
		added, err := addedMarkers(ctx, dir, side, now)
		if err != nil {
			return nil, err
		}
		files := slices.Sorted(maps.Keys(added))
		if i > 0 {
			files = slices.DeleteFunc(left, func(file string) bool { return !slices.Contains(files, file) })
		}
		left = files
	}
	return left, nil
}

// Committed returns the files that have got a conflict of this repository between two commits as git
// has written it. An example of one in a text names no commit that is here.
func Committed(ctx context.Context, dir, from, to string) ([]string, error) {
	added, err := addedMarkers(ctx, dir, from, to)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, file := range slices.Sorted(maps.Keys(added)) {
		for _, line := range added[file] {
			of := named.FindStringSubmatch(line)
			if of == nil {
				continue
			}
			commit, err := gitref.Tip(ctx, dir, of[1])
			if err != nil {
				return nil, err
			}
			if commit != "" {
				files = append(files, file)
				break
			}
		}
	}
	return files, nil
}

// addedMarkers returns the markers by file that the commit to has and the commit from has not.
func addedMarkers(ctx context.Context, dir, from, to string) (map[string][]string, error) {
	out, err := cmdexec.Git(dir, "diff", "--name-only", "-z", "--no-ext-diff", "--no-textconv", "-G"+marker, from, to, "--").WithContext(ctx).OutputBytes()
	if err != nil {
		return nil, fmt.Errorf("look for markers of a conflict in %s: %w", dir, err)
	}
	files := names(out)
	if len(files) == 0 {
		return nil, nil
	}
	had, err := markersIn(ctx, dir, from, files)
	if err != nil {
		return nil, err
	}
	added, err := markersIn(ctx, dir, to, files)
	maps.DeleteFunc(added, func(file string, lines []string) bool {
		added[file] = slices.DeleteFunc(lines, func(line string) bool { return slices.Contains(had[file], line) })
		return len(added[file]) == 0
	})
	return added, err
}

// markersIn returns the markers of a conflict in some files of a commit.
func markersIn(ctx context.Context, dir, commit string, files []string) (map[string][]string, error) {
	out, err := cmdexec.Git(dir, append([]string{"--literal-pathspecs", "grep", "--no-color", "--no-line-number", "--no-column", "-I", "-z", "-E", marker, commit, "--"}, files...)...).WithContext(ctx).Output()
	if err != nil && !gitrun.SaidNo(ctx, err) { // no: there are none
		return nil, fmt.Errorf("look for markers of a conflict in %s: %w", dir, err)
	}
	found := map[string][]string{}
	for line := range strings.Lines(out) {
		if at, text, is := strings.Cut(strings.TrimPrefix(line, commit+":"), "\x00"); is {
			found[at] = append(found[at], strings.TrimSpace(text))
		}
	}
	return found, nil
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
