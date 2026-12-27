// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/google/uuid"
	"latere.ai/x/pkg/cmdexec"
	"latere.ai/x/pkg/gitutil"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitremote"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/teamboard"
)

// Work that has begun gets from one computer to another by way of the remote of its
// repositories: as a branch that is there only until the other computer has it, or as the
// branch of the pull request that the work is in.

// carriedBranch is the form of a branch that HandOver makes.
var carriedBranch = regexp.MustCompile(`^task/[0-9a-f]{8}-[0-9a-f]{8}$`)

// An Unfinished says that the agent of a task has left a command of git half way.
type Unfinished struct{ Command, Folder string }

func (e *Unfinished) Error() string {
	return fmt.Sprintf("git %s is not finished in %s", e.Command, filepath.Base(e.Folder))
}

// HandOver commits what a task has not committed, and pushes its work to where another
// computer can get it. It returns the work by folder, without the names of the repositories,
// and nothing for a folder in which there is none. The caller has seen to it that nothing
// works on the task.
func (r *Runner) HandOver(ctx context.Context, task *store.Task) (map[string]teamboard.Work, error) {
	handed := map[string]teamboard.Work{}
	if len(task.WorktreePaths) == 0 {
		return handed, nil
	}
	if _, _, err := r.EnsureTaskWorktrees(task.ID, task.WorktreePaths, task.BranchName); errors.Is(err, errWorkLost) {
		return handed, nil
	} else if err != nil {
		return nil, err
	}
	for _, folder := range slices.Sorted(maps.Keys(task.WorktreePaths)) {
		if !gitutil.IsGitRepo(folder) {
			continue // a copy, whose work no remote has a place for
		}
		if err := commitSoFar(ctx, task, folder); err != nil {
			return nil, err
		}
		work, err := r.pushWork(ctx, task, folder)
		if err != nil {
			return nil, err
		}
		if work.Commit != "" {
			handed[folder] = work
		}
	}
	return handed, nil
}

// commitSoFar commits what is not in a commit yet. No hook of the person runs, because they
// check work that is finished.
func commitSoFar(ctx context.Context, task *store.Task, folder string) error {
	worktree := task.WorktreePaths[folder]
	if err := checkWorktree(folder, worktree); err != nil {
		return err
	}
	if command, err := gitbranch.Unfinished(ctx, worktree); err != nil {
		return err
	} else if command != "" {
		return &Unfinished{command, folder}
	}
	change, err := stageWorktree(ctx, folder, worktree)
	if err != nil || change == nil {
		return err
	}
	args := append(append([]string{"-C", worktree}, gitutil.GlobalIdentityOverrides(ctx)...), "commit", "--no-verify", "-m", "Work so far: "+task.Label())
	if out, err := cmdexec.New("git", args...).WithContext(ctx).Combined(); err != nil {
		return gitFailure("git commit", folder, err, out)
	}
	return nil
}

// pushWork pushes the commits that a task has made in a folder. Without one, there is no
// commit in the answer either.
func (r *Runner) pushWork(ctx context.Context, task *store.Task, folder string) (teamboard.Work, error) {
	worktree := task.WorktreePaths[folder]
	target, err := Target(task, folder)
	if err != nil {
		return teamboard.Work{}, err
	}
	upstream := gitbranch.Upstream(ctx, folder, target)
	has, err := hasWork(ctx, folder, worktree, target, upstream)
	if err != nil || !has {
		return teamboard.Work{}, err
	}
	head, err := gitbranch.Tip(ctx, worktree, "HEAD")
	if err != nil {
		return teamboard.Work{}, err
	}
	work := teamboard.Work{Branch: branchOf(task.ID) + "-" + short(head), Commit: head, Target: upstream}
	if p := task.Pulls[folder]; p.IsOpen() {
		work.Branch = cmp.Or(p.Branch, task.BranchName)
		work.Pull = &teamboard.Pull{ID: p.ID, Number: p.Number, URL: p.URL, Head: head}
	}
	return work, gitremote.Push(ctx, folder, head+":"+gitbranch.Local(work.Branch))
}

// hasWork reports whether a worktree has a commit that is not on its target, here or on the
// remote.
func hasWork(ctx context.Context, folder, worktree, target, upstream string) (bool, error) {
	var on []string
	for _, ref := range []string{gitbranch.Local(target), gitbranch.Remote(upstream)} {
		tip, err := gitbranch.Tip(ctx, folder, ref)
		if err != nil {
			return false, err
		}
		if tip != "" {
			on = append(on, tip)
		}
	}
	if len(on) == 0 {
		return true, nil // the target is gone, so nothing says that the work is somewhere else
	}
	head, err := gitbranch.Tip(ctx, worktree, "HEAD")
	if err != nil {
		return false, err
	}
	fork, err := gitbranch.Fork(ctx, worktree, on...)
	return fork != head, err
}

// TakeUp makes the worktrees in which a new task with the given ID goes on with what was
// handed over, by folder. In the other folders it begins anew, and so it does where the
// remote has lost the work: these are named in lost. The caller creates the task, and calls
// DropBranch then.
func (r *Runner) TakeUp(ctx context.Context, id uuid.UUID, folders []string, handed map[string]teamboard.Work) (work store.Work, lost []string, err error) {
	work = store.Work{Branch: branchOf(id), Worktrees: r.planWorktrees(id, folders), Targets: map[string]string{}, Pulls: map[string]store.PullRef{}}
	for _, folder := range slices.Sorted(maps.Keys(work.Worktrees)) {
		theirs, there := handed[folder]
		if there {
			if there, err = fetchWork(ctx, folder, theirs); err == nil && !there {
				lost = append(lost, folder)
			}
		}
		if err == nil {
			err = r.beginWith(ctx, folder, work, theirs, there)
		}
		if err != nil {
			r.CleanupWorktrees(id, work.Worktrees, work.Branch)
			return store.Work{}, nil, err
		}
	}
	return work, lost, nil
}

// fetchWork gets the commit of somebody else's work, and reports whether the remote has it.
func fetchWork(ctx context.Context, folder string, w teamboard.Work) (there bool, err error) {
	if here, err := gitbranch.Tip(ctx, folder, w.Commit); err != nil || here != "" {
		return here != "", err
	}
	refs, err := gitremote.Refs(ctx, folder, gitbranch.Local(w.Branch))
	if err != nil || refs[""] == "" {
		return false, err
	}
	if err := gitremote.Fetch(ctx, folder, gitbranch.Local(w.Branch)); err != nil {
		return false, err
	}
	here, err := gitbranch.Tip(ctx, folder, w.Commit)
	return here != "", err
}

// beginWith makes the worktree of one folder: at the commit of somebody else's work, or as
// that of any new task.
func (r *Runner) beginWith(ctx context.Context, folder string, work store.Work, theirs teamboard.Work, there bool) error {
	if !there {
		r.worktreeMu.Lock()
		defer r.worktreeMu.Unlock()
		made, err := ensureWorktree(ctx, folder, work.Worktrees[folder], work.Branch, beginning{}, true)
		if made.target != "" {
			work.Targets[folder] = made.target
		}
		return err
	}
	target, err := targetHere(ctx, folder, theirs.Target)
	if err != nil {
		return err
	}
	work.Targets[folder] = target
	if p := theirs.Pull; p != nil {
		work.Pulls[folder] = store.PullRef{ID: p.ID, Number: p.Number, URL: p.URL, Branch: theirs.Branch, Head: theirs.Commit}
	}
	return r.beginAt(ctx, folder, work.Worktrees[folder], work.Branch, theirs.Commit)
}

// targetHere returns the branch for the work of somebody else: the one that they name when
// it is known here, and otherwise the one that the person has checked out.
func targetHere(ctx context.Context, folder, named string) (string, error) {
	for _, ref := range []string{gitbranch.Local(named), gitbranch.Remote(named)} {
		if tip, err := gitbranch.Tip(ctx, folder, ref); err != nil || tip != "" {
			return named, err
		}
	}
	return gitutil.DefaultBranch(folder)
}

// DropBranch removes a branch from the remote that was there only to hand work over. That
// of a pull request stays, and so does one that somebody has pushed to since.
func (r *Runner) DropBranch(ctx context.Context, folder string, w teamboard.Work) {
	if w.Pull != nil || !carriedBranch.MatchString(w.Branch) {
		return
	}
	if err := gitremote.Replace(ctx, folder, gitbranch.Local(w.Branch), w.Commit, ""); err != nil {
		logger.Runner.WarnContext(ctx, "a branch that nobody needs stays on the remote", "folder", folder, "branch", w.Branch, "error", err)
	}
}
