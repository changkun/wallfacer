// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/gitutil"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// SyncWorktrees rebases all task worktrees onto the latest default branch
// without merging. On success the task is restored to prevStatus. If
// conflicts cannot be automatically resolved after retries, the task remains
// in_progress and Run() is invoked so the agent can resolve them
// interactively; the task returns to prevStatus only after the agent finishes.
func (r *Runner) SyncWorktrees(taskID uuid.UUID, sessionID string, prevStatus store.TaskStatus) {
	// Stop the per-task worker before rebasing — the worker holds bind mounts
	// to the worktree. It will be auto-recreated on the next Launch() call.
	r.StopTaskWorker(taskID)

	bgCtx := r.shutdownCtx
	testStateInvalidated := false

	statusSet := false
	defer func() {
		if p := recover(); p != nil {
			logger.Runner.Error("sync panic", "task", taskID, "panic", p)
		}
		if !statusSet {
			// Use ForceUpdateTaskStatus because this recovery path may need
			// transitions not in the normal state machine (e.g. failed → waiting).
			restoreStatus := prevStatus
			if restoreStatus == store.TaskStatusFailed {
				restoreStatus = store.TaskStatusWaiting
			}
			_ = r.taskStore(taskID).ForceUpdateTaskStatus(bgCtx, taskID, restoreStatus)

			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeStateChange,

				store.NewStateChangeData(store.TaskStatusInProgress, restoreStatus, store.TriggerSystem, nil))
		}
	}()

	task, err := r.taskStore(taskID).GetTask(bgCtx, taskID)
	if err != nil {
		logger.Runner.Error("sync: get task", "task", taskID, "error", err)
		return
	}

	timeout := time.Duration(task.Timeout) * time.Minute
	if timeout <= 0 {
		timeout = constants.DefaultTaskTimeout
	}
	ctx, cancel := context.WithTimeout(bgCtx, timeout)
	defer cancel()

	_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

		"result": "Syncing worktrees with latest changes on default branch...",
	})

	for repoPath, worktreePath := range task.WorktreePaths {
		if _, statErr := os.Stat(worktreePath); statErr != nil {
			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

				"result": fmt.Sprintf("Skipping %s — worktree no longer exists on disk.", filepath.Base(repoPath)),
			})
			continue
		}
		if !gitutil.IsGitRepo(repoPath) {
			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

				"result": fmt.Sprintf("Skipping %s — not a git repository, cannot sync.", filepath.Base(repoPath)),
			})
			continue
		}

		// Fetch from remote so CommitsBehind operates on up-to-date refs.
		if fetchErr := gitutil.FetchOrigin(repoPath); fetchErr != nil {
			logger.Runner.Warn("sync: git fetch failed, continuing with local refs",
				"task", taskID, "repo", repoPath, "error", fetchErr)
		}

		defBranch, err := gitutil.DefaultBranch(repoPath)
		if err != nil {
			statusSet = true
			r.failSync(bgCtx, taskID, sessionID, task.Turns,
				fmt.Sprintf("defaultBranch for %s: %v", filepath.Base(repoPath), err))
			return
		}

		n, behindErr := gitutil.CommitsBehind(repoPath, worktreePath)
		if behindErr != nil {
			logger.Runner.Warn("CommitsBehind failed, skipping rebase", "task", taskID, "repo", filepath.Base(repoPath), "error", behindErr)
		}
		if n == 0 {
			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

				"result": fmt.Sprintf("%s is already up to date with %s.", filepath.Base(repoPath), defBranch),
			})
			continue
		}

		_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

			"result": fmt.Sprintf("Rebasing %s onto %s (%d new commit(s))...", filepath.Base(repoPath), defBranch, n),
		})

		stashed := gitutil.StashIfDirty(worktreePath)

		var rebaseErr error
		conflictDetected := false
		for attempt := 1; attempt <= constants.MaxRebaseRetries; attempt++ {
			rebaseErr = gitutil.RebaseOntoDefault(repoPath, worktreePath)
			if rebaseErr == nil {
				break
			}
			if !isConflictError(rebaseErr) {
				// Non-conflict git error (e.g. invalid ref, detached HEAD):
				// bail out immediately without retrying.
				break
			}
			conflictDetected = true
			if attempt == constants.MaxRebaseRetries {
				break
			}
			logger.Runner.Warn("sync rebase conflict, invoking resolver",
				"task", taskID, "repo", repoPath, "attempt", attempt)
			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

				"result": fmt.Sprintf("Conflict in %s — running resolver (attempt %d/%d)...",
					filepath.Base(repoPath), attempt, constants.MaxRebaseRetries),
			})
			if resolveErr := r.resolveConflicts(ctx, taskID, repoPath, worktreePath, sessionID, defBranch, ConflictResolverTriggerSync, attempt, constants.MaxRebaseRetries); resolveErr != nil {
				rebaseErr = fmt.Errorf("conflict resolution failed: %w", resolveErr)
				break
			}
		}

		var stashPopErr error
		if stashed {
			if rebaseErr == nil {
				// Rebase succeeded — try to restore stashed changes on top.
				stashPopErr = gitutil.StashPop(worktreePath)
			} else {
				// Rebase failed/aborted — try to restore stashed changes.
				// The branch may have been modified by the conflict resolver,
				// so the pop can fail even though the rebase was aborted.
				stashPopErr = gitutil.StashPop(worktreePath)
				if stashPopErr != nil {
					logger.Runner.Error("sync: stash pop failed after aborted rebase",
						"task", taskID, "repo", repoPath, "error", stashPopErr)
				}
			}
		}

		if rebaseErr != nil {
			statusSet = true
			if !conflictDetected {
				// Non-conflict git error: fail the task so the user can see
				// what went wrong (e.g. invalid ref, detached HEAD).
				msg := fmt.Sprintf("rebase in %s: %v", filepath.Base(worktreePath), rebaseErr)
				if stashPopErr != nil {
					msg += "; uncommitted changes are saved in git stash"
				}
				r.failSync(bgCtx, taskID, sessionID, task.Turns, msg)
				return
			}
			// Conflict (or failed conflict resolution): keep the task
			// in_progress and hand off to the agent so it can resolve
			// interactively. The rebase was aborted by RebaseOntoDefault, so
			// the worktree is clean on the task branch.
			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

				"result": fmt.Sprintf(
					"Sync conflict in %s could not be automatically resolved — "+
						"handing off to agent for interactive resolution.",
					filepath.Base(repoPath),
				),
			})
			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]any{

				"phase":        "conflict_resolver",
				"status":       "handoff",
				"trigger":      string(ConflictResolverTriggerSync),
				"repo":         filepath.Base(repoPath),
				"attempt":      constants.MaxRebaseRetries,
				"max_attempts": constants.MaxRebaseRetries,
				"result":       fmt.Sprintf("Automatic conflict resolver exhausted retries for %s. Handing off to the main agent for interactive resolution.", filepath.Base(repoPath)),
			})
			if !testStateInvalidated {
				_ = r.taskStore(taskID).UpdateTaskTestRun(bgCtx, taskID, false, "")

			}
			conflictPrompt := fmt.Sprintf(
				"Syncing your worktree with the latest %s branch failed due to conflicting "+
					"changes in %s. The rebase was aborted and the worktree is back to its "+
					"pre-sync state.\n\n"+
					"Please incorporate the upstream changes:\n"+
					"1. Run `git log HEAD..%s` to see what changed upstream\n"+
					"2. Run `git diff HEAD..%s -- .` to inspect the upstream diff\n"+
					"3. Update your code to be compatible with those upstream changes\n"+
					"4. Commit the updated changes\n\n"+
					"Once your changes are committed and compatible, the sync will be retried.",
				defBranch, filepath.Base(worktreePath), defBranch, defBranch,
			)
			if stashPopErr != nil {
				conflictPrompt += fmt.Sprintf(
					"\n\nIMPORTANT: You had uncommitted changes before the sync that could not " +
						"be automatically restored. They are saved in the git stash.\n" +
						"After resolving the conflict above:\n" +
						"1. Run `git stash show -p` to see what was stashed\n" +
						"2. Run `git stash pop` to restore the uncommitted changes\n" +
						"3. Resolve any conflicts from the stash pop\n" +
						"Do NOT discard the stash — it contains your work in progress.",
				)
			}
			r.Run(taskID, conflictPrompt, sessionID, false)
			return
		}

		// Rebase succeeded but stash pop failed: the uncommitted changes
		// conflict with the rebased state. The stash entry is preserved.
		// Hand off to the agent to integrate those changes manually.
		if stashPopErr != nil {
			statusSet = true
			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

				"result": fmt.Sprintf(
					"Rebase of %s succeeded, but restoring uncommitted changes failed "+
						"(they conflict with the rebased code). The changes are saved in "+
						"`git stash list`. Handing off to agent to re-apply them.",
					filepath.Base(repoPath)),
			})
			if !testStateInvalidated {
				_ = r.taskStore(taskID).UpdateTaskTestRun(bgCtx, taskID, false, "")

			}
			stashPrompt := fmt.Sprintf(
				"The worktree %s was successfully rebased onto %s, but your "+
					"uncommitted changes could not be automatically restored because "+
					"they conflict with the rebased code.\n\n"+
					"Your uncommitted work is saved in the git stash. Please:\n"+
					"1. Run `git stash show -p` to see what was stashed\n"+
					"2. Run `git stash pop` to attempt restoring (may produce conflicts)\n"+
					"3. Resolve any conflicts, ensuring your changes work with the updated code\n"+
					"4. Commit the result\n\n"+
					"Do NOT discard the stash — it contains your work in progress.",
				filepath.Base(worktreePath), defBranch,
			)
			r.Run(taskID, stashPrompt, sessionID, false)
			return
		}

		_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

			"result": fmt.Sprintf("Successfully synced %s with %s.", filepath.Base(repoPath), defBranch),
		})
		if !testStateInvalidated && conflictDetected {
			_ = r.taskStore(taskID).UpdateTaskTestRun(bgCtx, taskID, false, "")

			testStateInvalidated = true
		}
	}

	statusSet = true
	// After a successful sync, restore to prevStatus — except when the task
	// was failed: putting it back to failed would be nonsensical (and can
	// cause retry loops). Restore failed tasks to waiting instead.
	// Use ForceUpdateTaskStatus because this may need transitions not in the
	// normal state machine (e.g. the task was force-moved to in_progress for sync).
	restoreStatus := prevStatus
	if restoreStatus == store.TaskStatusFailed {
		restoreStatus = store.TaskStatusWaiting
	}
	_ = r.taskStore(taskID).ForceUpdateTaskStatus(bgCtx, taskID, restoreStatus)

	_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeStateChange,

		store.NewStateChangeData(store.TaskStatusInProgress, restoreStatus, store.TriggerSystem, nil))
	_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

		"result": "Sync complete. Worktrees are up to date with the default branch.",
	})
	logger.Runner.Info("sync completed", "task", taskID)
}

// failSync transitions a task to "failed" after a sync error.
func (r *Runner) failSync(ctx context.Context, taskID uuid.UUID, sessionID string, turns int, msg string) {
	logger.Runner.Error("sync failed", "task", taskID, "error", msg)
	_ = r.taskStore(taskID).InsertEvent(ctx, taskID, store.EventTypeError, map[string]string{"error": msg})

	_ = r.taskStore(taskID).UpdateTaskStatus(ctx, taskID, store.TaskStatusFailed)

	_ = r.taskStore(taskID).SetTaskFailureCategory(ctx, taskID, store.FailureCategorySyncError)

	_ = r.taskStore(taskID).InsertEvent(ctx, taskID, store.EventTypeStateChange,

		store.NewStateChangeData(store.TaskStatusInProgress, store.TaskStatusFailed, store.TriggerSystem, nil))
	_ = r.taskStore(taskID).UpdateTaskResult(ctx, taskID, "Sync failed: "+msg, sessionID, "sync_failed", turns)

}
