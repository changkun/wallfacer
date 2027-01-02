// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"latere.ai/x/wallfacer/internal/pkg/foldercopy"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// Target has the branch stored with the task when its work begins, so that a person who checks out
// another branch meanwhile does not redirect the work.
func (w work) Target(ctx context.Context, folder string) (place.Target, error) {
	branch, err := targetOf(ctx, w.task, folder)
	if err != nil {
		return place.Target{}, err
	}
	return TipsOf(ctx, folder, branch)
}

func targetOf(ctx context.Context, task *store.Task, repo string) (string, error) {
	if branch := task.Targets[repo]; branch != "" {
		return branch, nil
	}
	return checkedOut(ctx, repo)
}

func checkedOut(ctx context.Context, repo string) (string, error) {
	branch, err := gitbranch.CheckedOut(ctx, repo)
	if err != nil {
		return "", fmt.Errorf("find the branch that %s has checked out: %w", repo, err)
	}
	return branch, nil
}

// TipsOf returns where a target is here, and the branch of the remote that it follows.
func TipsOf(ctx context.Context, repo, branch string) (place.Target, error) {
	return TipsAt(ctx, repo, branch, gitbranch.Upstream(ctx, repo, branch))
}

// TipsAt is [TipsOf] for a target that is known to follow the branch upstream.
func TipsAt(ctx context.Context, repo, branch, upstream string) (place.Target, error) {
	at := place.Target{Branch: branch}
	var err error
	if at.Here, err = gitref.Tip(ctx, repo, gitbranch.Local(branch)); err == nil {
		at.Remote, err = gitref.Tip(ctx, repo, gitbranch.Remote(upstream))
	}
	return at, err
}

// ForkPoint returns the commit that the work of a task in repo builds on. What comes after it
// is the work. It is the last commit of the target that the work contains, on this computer or
// on the remote, or the one that the work was begun from or put on, if that is later: the
// person can have taken commits out of the target meanwhile, which are not work. When the target
// is gone altogether, everything since the beginning is work.
func ForkPoint(ctx context.Context, task *store.Task, repo string) (string, error) {
	if task.IsPart() {
		return whereAPartBegins(ctx, task, repo)
	}
	branch, err := targetOf(ctx, task, repo)
	if err != nil {
		return "", err
	}
	worktree := workcopy.At(task.WorktreePaths[repo])
	start, err := workcopy.Start(ctx, task.WorktreePaths[repo])
	if err != nil {
		return "", err
	}
	if head, err := gitref.Tip(ctx, worktree, "HEAD"); err == nil && head != "" && head == start {
		return start, nil // nothing is committed, so the target can have no later one of it
	}
	all, err := OnTarget(ctx, repo, worktree, branch, gitbranch.Upstream(ctx, repo, branch))
	if err != nil {
		return "", err
	}
	if len(all) == 0 && start == "" {
		return "", &place.NoBranch{Folder: repo, Branch: branch}
	} else if len(all) == 0 {
		return gitbranch.Fork(ctx, worktree, "HEAD", start)
	}
	return BeginningOf(ctx, worktree, start, all)
}

// whereAPartBegins is ForkPoint for a part, which goes on no branch of the person. Its work builds
// on the commit of its lead that its copy was made from, or on a later one that its agent was asked
// to put it on.
func whereAPartBegins(ctx context.Context, part *store.Task, repo string) (string, error) {
	start, err := workcopy.Start(ctx, part.WorktreePaths[repo])
	if err != nil {
		return "", err
	}
	return BeginningOf(ctx, workcopy.At(part.WorktreePaths[repo]), start, []string{cmp.Or(part.BaseCommitHashes[repo], start)})
}

// OnTarget returns the commits that the target is at: here, on the remote, and on the remote as
// the working copy knows it. An agent can have fetched or pushed there itself.
func OnTarget(ctx context.Context, repo, worktree, target, upstream string) (on []string, err error) {
	theirs, err := TipsAt(ctx, repo, target, upstream)
	if err != nil {
		return nil, err
	}
	known, err := gitref.Tip(ctx, worktree, gitbranch.Remote(upstream))
	if err != nil {
		return nil, err
	}
	for _, tip := range []string{theirs.Here, theirs.Remote, known} {
		if tip != "" && !slices.Contains(on, tip) {
			on = append(on, tip)
		}
	}
	return on, nil
}

// BeginningOf is [ForkPoint] for a working copy that was begun at start, and the commits that its
// target is at.
func BeginningOf(ctx context.Context, worktree, start string, on []string) (string, error) {
	head, err := gitref.Tip(ctx, worktree, "HEAD")
	if err != nil {
		return "", err
	}
	fork, err := gitbranch.Fork(ctx, worktree, head, on...)
	if err != nil || start == "" || start == fork {
		return fork, err
	}
	// An agent can have put its work on another commit itself.
	if later, err := gitbranch.Has(ctx, worktree, start, fork); err != nil || !later {
		return fork, err
	}
	if has, err := gitbranch.Has(ctx, worktree, head, start); err != nil || !has {
		return fork, err
	}
	return start, nil
}

// Behind counts as of the last fetch. A target that does not exist has no commits, and a part goes on
// none. A task that syncs the target has its commits in another form, and takes what came to it since
// when it lands.
func (w work) Behind(ctx context.Context, folder string, land shipchoice.Land) (int, error) {
	if w.task.IsPart() || w.task.Syncs != nil {
		return 0, nil
	}
	at, err := w.Target(ctx, folder)
	if err != nil {
		return 0, err
	}
	return gitbranch.Missing(ctx, workcopy.At(w.task.WorktreePaths[folder]), at.On(land)...)
}

// Begins is the last commit of the target when the work shares no history with it, or the one that
// the work was begun from when the target is gone.
func (w work) Begins(ctx context.Context, folder string) (string, error) {
	base, err := w.builtOn(ctx, folder)
	if err == nil || foldercopy.Is(w.task.WorktreePaths[folder]) {
		return base, err
	}
	at, err := w.Target(ctx, folder)
	if err != nil {
		return "", err
	}
	start, err := workcopy.Start(ctx, w.task.WorktreePaths[folder])
	if err != nil {
		return "", err
	}
	if base := cmp.Or(at.Here, at.Remote, start); base != "" {
		return base, nil
	}
	return "", &place.NoBranch{Folder: folder, Branch: at.Branch}
}

// builtOn returns the commit that the work in a folder is built on.
func (w work) builtOn(ctx context.Context, folder string) (string, error) {
	if copied := w.task.WorktreePaths[folder]; foldercopy.Is(copied) {
		return foldercopy.FirstCommit(ctx, copied)
	}
	return ForkPoint(ctx, w.task, folder)
}
