// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/foldercopy"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
	"latere.ai/x/wallfacer/internal/pkg/gitremote"
	"latere.ai/x/wallfacer/internal/pkg/sentence"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// syncRun brings the targets of a task into its worktrees.
type syncRun struct {
	taskRecord
	r    *Runner
	home home
}

// SyncWorktrees rebases the worktrees of a task onto what its work would land on,
// without landing anything. The task is in progress for as long and then returns
// to the status it had, or to waiting when it had failed.
//
// A conflict goes to the task's agent as a message, and the task goes on from
// there as after any other. The repositories that come later are then not synced.
func (r *Runner) SyncWorktrees(taskID uuid.UUID, prevStatus store.TaskStatus) {
	x := &syncRun{taskRecord: r.record(taskID), r: r, home: r.homeOf(taskID)}
	back := prevStatus
	if back == store.TaskStatusFailed {
		back = store.TaskStatusWaiting
	}
	defer func() {
		if p := recover(); p != nil {
			logger.Runner.Error("sync panic", "task", taskID, "panic", p)
			x.event(store.EventTypeError, map[string]string{"error": fmt.Sprintf("The sync broke down: %v", p)})
			x.leave(back)
		}
	}()
	task, err := x.read()
	if err != nil {
		logger.Runner.Error("sync: get task", "task", taskID, "error", err)
		return
	}
	repos := slices.Sorted(maps.Keys(task.WorktreePaths))
	for i, repo := range repos {
		if r.isCancelled(taskID) {
			x.leave(back)
			return
		}
		err := x.syncRepo(r.shutdownCtx, task, repo)
		conflict, isConflict := errors.AsType[*toAgent](err)
		switch {
		case err == nil:
		case isConflict:
			x.handOver(conflict, repos[i+1:], prevStatus == store.TaskStatusWaiting)
			return
		default:
			r.failTask(x.taskRecord, failure{
				err: err, category: store.FailureCategorySyncError, text: fmt.Sprintf("Sync failed: %v", err), stop: "sync_failed",
			})
			return
		}
	}
	x.leave(back)
	logger.Runner.Info("sync completed", "task", taskID)
}

// leave returns the task to the status it had before. One that was cancelled in
// the meantime stays so.
func (x *syncRun) leave(back store.TaskStatus) {
	if _, ok := x.r.underWay(x.taskRecord); !ok || x.move(back, store.TriggerSystem) != nil {
		return
	}
	if x.r.wake(x.taskRecord) {
		x.r.RunBackground(x.id)
	}
}

// skip says why a repository stays as it is.
func (x *syncRun) skip(name, why string) {
	x.note(fmt.Sprintf("%s was not synced: %s.", name, why))
}

// syncRepo rebases one worktree. The error is a *toAgent when the agent of the
// task has to go on with it.
func (x *syncRun) syncRepo(ctx context.Context, task *store.Task, repo string) error {
	name, worktree := filepath.Base(repo), task.WorktreePaths[repo]
	switch {
	case foldercopy.Is(worktree), !gitfolder.IsIn(repo):
		x.skip(name, "it is not a git repository")
		return nil
	case task.Syncs != nil:
		x.skip(name, "the task itself syncs its branch when it is merged")
		return nil
	case !onDisk(worktree) && (workcopy.Copy{Folder: repo, Dir: worktree}).State() == workcopy.Lost:
		x.skip(name, "its working copy no longer exists")
		return nil
	}
	if err := x.r.refreshCopy(x.taskRecord, task, repo); err != nil {
		return err
	}
	before, err := x.r.place.Work(task).Target(ctx, repo)
	if err != nil {
		return err
	}
	target, way := before.Branch, x.r.wayOf(ctx, x.home, task, repo)
	if way != shipchoice.LandHere {
		if err := gitremote.Fetch(ctx, repo); err != nil {
			logger.Runner.Warn("sync: fetch", "task", x.id, "repo", repo, "error", err)
			x.note(fmt.Sprintf("%s could not be fetched from its remote. The local commits are used: %v", name, err))
		}
	}
	at, err := computer.TipsOf(ctx, repo, target)
	if err != nil {
		return err
	}
	base, err := baseOf(ctx, repo, at, way)
	if still, ok := errors.AsType[*standstill](err); ok {
		x.skip(name, still.Error())
		return nil
	}
	if err != nil {
		return err
	}
	if base == "" {
		x.skip(name, fmt.Sprintf("the branch %s no longer exists", target))
		return nil
	}
	behind, err := gitbranch.Missing(ctx, worktree, base)
	if err != nil {
		x.skip(name, fmt.Sprintf("it could not be compared with %s: %v", target, err))
		return nil
	}
	if behind == 0 {
		x.note(fmt.Sprintf("%s was already up to date with %s.", name, target))
		return nil
	}
	there := x.onto(ctx, x.r.place, task, repo, base)
	if err := x.rebase(ctx, &share{folder: repo, worktree: worktree, target: target, base: base, pull: task.Pulls[repo]}); err != nil {
		return err
	}
	there()
	x.note(fmt.Sprintf("Synced %s with %s (%s).", name, target, commits(behind)))
	return nil
}

// rebase rebases a worktree. Its uncommitted changes are in a commit of their own
// meanwhile, so that they move along or are what the conflict is about.
func (x *syncRun) rebase(ctx context.Context, p *share) error {
	if err := gitbranch.Park(ctx, p.worktree); err != nil {
		return err
	}
	err := x.r.goOn(ctx, p)
	if err == nil {
		err = x.r.rebase(ctx, p)
	}
	if unparkErr := gitbranch.Unpark(context.WithoutCancel(ctx), p.worktree); unparkErr != nil {
		return errors.Join(err, unparkErr)
	}
	return err
}

// handOver gives the task's own agent a turn with a worktree that the sync could
// not finish, and names the repositories that are left.
func (x *syncRun) handOver(u *toAgent, left []string, waiting bool) {
	if _, ok := x.r.underWay(x.taskRecord); !ok {
		return // cancelled, or the server stops
	}
	x.note(sentence.All(u.note, "The agent resolves it."))
	for _, repo := range left {
		x.note(sentence.All(fmt.Sprintf("%s was not synced, because the sync stopped at another repository.", filepath.Base(repo)), "Sync again when the agent is done."))
	}
	if waiting {
		x.event(store.EventTypeSpanEnd, store.WaitingSpan)
	}
	if _, err := x.store.Post(x.ctx, x.id, u.Message); err != nil {
		x.r.failTask(x.taskRecord, failure{err: err})
		return
	}
	x.r.Run(x.id)
}
