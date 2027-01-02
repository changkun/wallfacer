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
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// Target returns the branch of a repository that the work of a task goes back
// onto. It is stored with the task when its work begins, so that a person who checks
// out another branch meanwhile does not redirect the work. Until then it is the one
// that is checked out now.
func Target(ctx context.Context, task *store.Task, repo string) (string, error) {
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

// Tips are the commits that a target is at, each empty where it does not exist.
type Tips struct {
	Here   string // the branch of this computer
	Remote string // that of the remote, as it was fetched last
}

// TipsOf returns where a target is here, and the branch of the remote that it follows.
func TipsOf(ctx context.Context, repo, branch string) (Tips, error) {
	return TipsAt(ctx, repo, branch, gitbranch.Upstream(ctx, repo, branch))
}

// TipsAt is [TipsOf] for a target that is known to follow the branch upstream.
func TipsAt(ctx context.Context, repo, branch, upstream string) (Tips, error) {
	here, err := gitref.Tip(ctx, repo, gitbranch.Local(branch))
	if err != nil {
		return Tips{}, err
	}
	remote, err := gitref.Tip(ctx, repo, gitbranch.Remote(upstream))
	return Tips{Here: here, Remote: remote}, err
}

// On returns the commits that work with this way to land builds on. Where the
// branch is only on the remote, that one counts in any case.
func (t Tips) On(land shipchoice.Land) []string {
	switch {
	case t.Here == "" && t.Remote == "":
		return nil
	case t.Here == "", t.Remote != "" && land.ByPull():
		return []string{t.Remote}
	case t.Remote == "" || land == shipchoice.LandHere:
		return []string{t.Here}
	default:
		return []string{t.Here, t.Remote}
	}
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
	branch, err := Target(ctx, task, repo)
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
		return "", &gitbranch.Gone{Repo: repo, Branch: branch}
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

// Behind counts the commits that the target of a task has in repo and its work
// has not, as of the last fetch. A target that does not exist has none, and a part goes on none. A
// task that syncs the target has its commits in another form, and takes what came to it since when
// it lands.
func Behind(ctx context.Context, task *store.Task, repo string, land shipchoice.Land) (int, error) {
	if task.IsPart() || task.Syncs != nil {
		return 0, nil
	}
	branch, err := Target(ctx, task, repo)
	if err != nil {
		return 0, err
	}
	t, err := TipsOf(ctx, repo, branch)
	if err != nil {
		return 0, err
	}
	return gitbranch.Missing(ctx, workcopy.At(task.WorktreePaths[repo]), t.On(land)...)
}

// WorkBegins returns the commit after which the changes of a task in a folder begin. When the
// work shares no history with its target, that is the last one of the target, or the one that the
// work was begun from when the target is gone.
func WorkBegins(ctx context.Context, task *store.Task, folder string) (string, error) {
	if copied := task.WorktreePaths[folder]; foldercopy.Is(copied) {
		return foldercopy.FirstCommit(ctx, copied)
	}
	if base, err := ForkPoint(ctx, task, folder); err == nil {
		return base, nil
	}
	target, err := Target(ctx, task, folder)
	if err != nil {
		return "", err
	}
	at, err := TipsOf(ctx, folder, target)
	if err != nil {
		return "", err
	}
	start, err := workcopy.Start(ctx, task.WorktreePaths[folder])
	if err != nil {
		return "", err
	}
	if base := cmp.Or(at.Here, at.Remote, start); base != "" {
		return base, nil
	}
	return "", &gitbranch.Gone{Repo: folder, Branch: target}
}
