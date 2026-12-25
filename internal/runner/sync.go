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
	"latere.ai/x/pkg/gitutil"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// syncRun brings the main branch of every repository into a task's worktrees.
type syncRun struct {
	taskRecord
	r       *Runner
	session string
}

// SyncWorktrees rebases the worktrees of a task onto the main branch of their
// repositories, without merging anything. The task is in progress for as long
// and then returns to the status it had, or to waiting when it had failed.
//
// An agent resolves conflicts. What it cannot resolve becomes a turn of the
// task's own agent, and the task goes on from there as after any other turn.
// The repositories that come later are then not synced.
func (r *Runner) SyncWorktrees(taskID uuid.UUID, sessionID string, prevStatus store.TaskStatus) {
	x := &syncRun{taskRecord: r.record(taskID), r: r, session: sessionID}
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
	ctx, cancel := context.WithTimeout(r.shutdownCtx, taskTimeout(task))
	defer cancel()

	repos := slices.Sorted(maps.Keys(task.WorktreePaths))
	for i, repo := range repos {
		err := x.syncRepo(ctx, repo, task.WorktreePaths[repo])
		conflict, handOver := errors.AsType[*unsettled](err)
		switch {
		case err == nil:
		case errors.Is(err, errStopped):
			x.leave(back)
			return
		case handOver:
			x.handOver(conflict, repos[i+1:], prevStatus == store.TaskStatusWaiting)
			return
		default:
			r.failTask(x.taskRecord, failure{
				err: err, category: store.FailureCategorySyncError, text: "Sync failed: " + err.Error(),
				session: sessionID, stop: "sync_failed",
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
	x.note(fmt.Sprintf("%s is not synced: %s.", name, why))
}

// syncRepo rebases one worktree. The error is an *unsettled when the task's own
// agent has to go on with it.
func (x *syncRun) syncRepo(ctx context.Context, repo, worktree string) error {
	name := filepath.Base(repo)
	if !onDisk(worktree) {
		x.skip(name, "its working copy no longer exists")
		return nil
	}
	if !gitutil.IsGitRepo(repo) {
		x.skip(name, "it is not a git repository")
		return nil
	}
	if gitutil.HasOriginRemote(repo) {
		if err := gitutil.FetchOrigin(repo); err != nil {
			logger.Runner.Warn("sync: fetch", "task", x.id, "repo", repo, "error", err)
			x.note(fmt.Sprintf("%s could not be fetched from its remote, so it is synced with the commits on this computer: %v", name, err))
		}
	}
	// The stash belongs to all worktrees of the repository, and a commit moves
	// its main branch. Another task must do neither until this one is done.
	mu := x.r.repoLock(repo)
	mu.Lock()
	defer mu.Unlock()
	if x.r.isCancelled(x.id) {
		return errStopped // while it waited
	}
	main, err := gitutil.DefaultBranch(repo)
	if err != nil {
		return fmt.Errorf("defaultBranch for %s: %w", name, err)
	}
	behind, err := gitutil.CommitsBehind(repo, worktree)
	if err != nil {
		x.skip(name, fmt.Sprintf("it could not be compared with %s: %v", main, err))
		return nil
	}
	if behind == 0 {
		x.note(fmt.Sprintf("%s was already up to date with %s.", name, main))
		return nil
	}
	if err := x.rebase(ctx, repo, worktree, main); err != nil {
		return err
	}
	x.note(fmt.Sprintf("Brought %s of %s into %s.", commits(behind), main, name))
	return nil
}

// rebase rebases a worktree. Its uncommitted changes are in git's stash
// meanwhile, and stay there when they do not fit any more.
func (x *syncRun) rebase(ctx context.Context, repo, worktree, main string) error {
	name := filepath.Base(repo)
	stashed := gitutil.StashIfDirty(worktree)
	conflicts, err := x.r.rebaseWithResolver(ctx, x.id, repo, worktree, x.session, main, ConflictResolverTriggerSync)
	var stash error
	if stashed {
		if stash = gitutil.StashPop(worktree); stash != nil {
			logger.Runner.Warn("sync: the uncommitted changes stay in the stash", "task", x.id, "repo", repo, "error", stash)
		}
	}
	switch {
	case err != nil && conflicts && !errors.Is(err, errStopped):
		u := &unsettled{
			repo:   name,
			note:   fmt.Sprintf("The conflict in %s could not be resolved. The agent of the task goes on with it.", name),
			prompt: fmt.Sprintf(conflictPrompt, main, filepath.Base(worktree)),
		}
		if stash != nil {
			u.prompt += conflictStashPrompt
		}
		return u
	case err != nil && stash != nil:
		return fmt.Errorf("rebase in %s: %w; uncommitted changes are saved in git stash", name, err)
	case err != nil:
		return fmt.Errorf("rebase in %s: %w", name, err)
	case stash != nil:
		return &unsettled{
			repo:   name,
			note:   fmt.Sprintf("%s is up to date with %s, but the uncommitted changes do not fit any more. They are in git's stash, and the agent of the task puts them back.", name, main),
			prompt: fmt.Sprintf(stashPrompt, filepath.Base(worktree), main),
		}
	case conflicts:
		// The resolution is code that no test and no review has seen.
		x.dropVerdicts()
	}
	return nil
}

// dropVerdicts removes the results of the last test and the last review.
func (x *syncRun) dropVerdicts() {
	x.check("the verdict", x.store.UpdateTaskTestRun(x.ctx, x.id, false, ""))
	x.check("the review", x.store.ClearReviewResult(x.ctx, x.id))
}

// unsettled is a worktree that the task's own agent has to put in order.
type unsettled struct {
	repo   string
	note   string // for the user
	prompt string // for the agent
}

func (u *unsettled) Error() string { return u.note }

// handOver gives the task's own agent a turn with a worktree that the sync
// could not finish, and names the repositories that are left.
func (x *syncRun) handOver(u *unsettled, left []string, waiting bool) {
	if _, ok := x.r.underWay(x.taskRecord); !ok {
		return // cancelled, or the server stops
	}
	x.event(store.EventTypeSystem, map[string]any{
		"phase":   "conflict_resolver",
		"status":  "handoff",
		"trigger": string(ConflictResolverTriggerSync),
		"repo":    u.repo,
		"result":  u.note,
	})
	for _, repo := range left {
		x.skip(filepath.Base(repo), "the sync stopped before it. Sync again when the agent is done")
	}
	x.dropVerdicts()
	if waiting {
		x.event(store.EventTypeSpanEnd, store.WaitingSpan)
	}
	if _, err := x.store.Post(x.ctx, x.id, store.Message{
		From: store.Sender{Kind: store.FromWallfacer}, About: store.AboutConflict, Text: u.prompt,
	}); err != nil {
		x.r.failTask(x.taskRecord, failure{err: err})
		return
	}
	x.r.Run(x.id)
}

// What the task's agent is told about an unsettled worktree.
const (
	// The main branch, the folder of the worktree.
	conflictPrompt = "Syncing your worktree with the latest %[1]s branch failed due to conflicting " +
		"changes in %[2]s. The rebase was aborted and the worktree is back to its " +
		"pre-sync state.\n\n" +
		"Please incorporate the upstream changes:\n" +
		"1. Run `git log HEAD..%[1]s` to see what changed upstream\n" +
		"2. Run `git diff HEAD..%[1]s -- .` to inspect the upstream diff\n" +
		"3. Update your code to be compatible with those upstream changes\n" +
		"4. Commit the updated changes"

	conflictStashPrompt = "\n\nIMPORTANT: You had uncommitted changes before the sync that could not " +
		"be automatically restored. They are saved in the git stash.\n" +
		"After resolving the conflict above:\n" +
		"1. Run `git stash show -p` to see what was stashed\n" +
		"2. Run `git stash pop` to restore the uncommitted changes\n" +
		"3. Resolve any conflicts from the stash pop\n" +
		"Do NOT discard the stash — it contains your work in progress."

	// The folder of the worktree, the main branch.
	stashPrompt = "The worktree %s was successfully rebased onto %s, but your " +
		"uncommitted changes could not be automatically restored because " +
		"they conflict with the rebased code.\n\n" +
		"Your uncommitted work is saved in the git stash. Please:\n" +
		"1. Run `git stash show -p` to see what was stashed\n" +
		"2. Run `git stash pop` to attempt restoring (may produce conflicts)\n" +
		"3. Resolve any conflicts, ensuring your changes work with the updated code\n" +
		"4. Commit the result\n\n" +
		"Do NOT discard the stash — it contains your work in progress."
)
