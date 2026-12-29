// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/logger"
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
	branch, err := gitbranch.CheckedOut(ctx, repo)
	if err != nil {
		return "", fmt.Errorf("find the branch that %s has checked out: %w", repo, err)
	}
	return branch, nil
}

// tips are the commits that a target is at, each empty where it does not exist.
type tips struct {
	here   string // the branch of this computer
	remote string // that of the remote, as it was fetched last
}

func readTips(ctx context.Context, repo, branch string) (tips, error) {
	return tipsOf(ctx, repo, branch, gitbranch.Upstream(ctx, repo, branch))
}

func tipsOf(ctx context.Context, repo, branch, upstream string) (tips, error) {
	here, err := gitref.Tip(ctx, repo, gitbranch.Local(branch))
	if err != nil {
		return tips{}, err
	}
	remote, err := gitref.Tip(ctx, repo, gitbranch.Remote(upstream))
	return tips{here: here, remote: remote}, err
}

// that returns the commits that work with this way to land builds on. Where the
// branch is only on the remote, that one counts in any case.
func (t tips) that(land shipchoice.Land) []string {
	switch {
	case t.here == "" && t.remote == "":
		return nil
	case t.here == "", t.remote != "" && land.ByPull():
		return []string{t.remote}
	case t.remote == "" || land == shipchoice.LandHere:
		return []string{t.here}
	default:
		return []string{t.here, t.remote}
	}
}

// ForkPoint returns the commit that the work of a task in repo builds on. What comes after it
// is the work. It is the last commit of the target that the work contains, on this computer or
// on the remote, or the one that the work was begun from or put on, if that is later: the
// person can have taken commits out of the target meanwhile, which are not work. When the target
// is gone altogether, everything since the beginning is work.
func ForkPoint(ctx context.Context, task *store.Task, repo string) (string, error) {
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
	all, err := onTarget(ctx, repo, worktree, branch, gitbranch.Upstream(ctx, repo, branch))
	if err != nil {
		return "", err
	}
	if len(all) == 0 && start == "" {
		return "", fmt.Errorf("%s has no branch %s any more", repo, branch)
	} else if len(all) == 0 {
		return gitbranch.Fork(ctx, worktree, "HEAD", start)
	}
	return beginningOf(ctx, worktree, start, all)
}

// onTarget returns the commits that the target is at: here, on the remote, and on the remote as
// the working copy knows it. An agent can have fetched or pushed there itself.
func onTarget(ctx context.Context, repo, worktree, target, upstream string) (on []string, err error) {
	theirs, err := tipsOf(ctx, repo, target, upstream)
	if err != nil {
		return nil, err
	}
	known, err := gitref.Tip(ctx, worktree, gitbranch.Remote(upstream))
	if err != nil {
		return nil, err
	}
	for _, tip := range []string{theirs.here, theirs.remote, known} {
		if tip != "" && !slices.Contains(on, tip) {
			on = append(on, tip)
		}
	}
	return on, nil
}

// beginningOf is ForkPoint for a working copy that was begun at start, and the commits that its
// target is at.
func beginningOf(ctx context.Context, worktree, start string, on []string) (string, error) {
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

// builtOn returns, by repository, the fork points of the work of a task. One that
// git cannot tell is left out: a test is worth the same without it.
func (r *Runner) builtOn(ctx context.Context, id uuid.UUID) map[string]string {
	on := map[string]string{}
	task, err := r.record(id).read()
	if err != nil {
		return on
	}
	for repo, worktree := range task.WorktreePaths {
		if foldercopy.Is(worktree) {
			continue
		}
		commit, err := ForkPoint(ctx, task, repo)
		if err != nil {
			logger.Runner.Warn("find what the tested work is built on", "task", id, "repo", repo, "error", err)
			continue
		}
		on[repo] = commit
	}
	return on
}

// putOn records that the work of a task in repo was put on the commit base, for
// its test: there may be commits in it that the test has not seen.
func (t taskRecord) putOn(ctx context.Context, tested store.Tested, repo, base string) {
	if tested.On == "" {
		return
	}
	_, since, err := gitbranch.Apart(ctx, repo, tested.On, base)
	t.cameIn(repo, since, err)
}

// cameIn stores how many commits a test has not seen, or logs why they could not
// be counted.
func (t taskRecord) cameIn(repo string, since int, err error) {
	if err == nil {
		err = t.store.SetSinceTest(t.ctx, t.id, repo, since)
	}
	t.check("what came in since the test", err)
}

// Behind counts the commits that the target of a task has in repo and its work
// has not, as of the last fetch. A target that does not exist has none.
func Behind(ctx context.Context, task *store.Task, repo string, land shipchoice.Land) (int, error) {
	branch, err := Target(ctx, task, repo)
	if err != nil {
		return 0, err
	}
	t, err := readTips(ctx, repo, branch)
	if err != nil {
		return 0, err
	}
	return gitbranch.Missing(ctx, workcopy.At(task.WorktreePaths[repo]), t.that(land)...)
}
