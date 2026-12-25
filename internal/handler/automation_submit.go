// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"time"

	"latere.ai/x/pkg/gitutil"
	"latere.ai/x/pkg/watcher"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// StartAutoSubmitter subscribes to store change notifications and automatically
// moves waiting tasks to done when they are verified (LastTestResult == "pass"),
// not behind the default branch tip, and have no unresolved worktree conflicts.
func (h *Handler) StartAutoSubmitter(ctx context.Context) {
	h.startWatcher(ctx, "auto-submit", watcher.Config{
		Wake:        h.newResubscribingWakeSource(),
		Interval:    constants.AutoSubmitInterval,
		SettleDelay: constants.WatcherSettleDelay,
		Action:      h.tryAutoSubmit,
	})
}

// autoSubmitCandidate holds a waiting task that has passed all eligibility checks
// and is ready for auto-submission.
type autoSubmitCandidate struct {
	task  store.Task
	store *store.Store
}

// readyToSubmit reports whether automation may finish the task, and whether it
// does so without a test. With reviews switched on, only a clean review counts.
// Otherwise the test has to pass, or, with tests switched off as well, the agent
// has to have ended its turn by itself.
func (h *Handler) readyToSubmit(t *store.Task) (ready, untested bool) {
	if h.reviewSupersedesTest(t) {
		return t.ReviewOutcome == store.ReviewClean, false
	}
	if t.LastTestResult == "" && value(t.StopReason) == "end_turn" && !h.AutotestEnabled() {
		return true, true
	}
	return t.LastTestResult == "pass", false
}

// tryAutoSubmit scans all waiting tasks and moves any that are verified
// (LastTestResult == "pass"), not behind the default branch, and free of
// worktree conflicts directly to done (via the commit pipeline if a session
// exists). Does nothing when auto-submit is disabled.
//
// Uses the two-phase protocol via runTwoPhase with promoteMu to coordinate
// with SubmitFeedback and other operations that transition waiting tasks.
// Without this lock, auto-submit can race with feedback: auto-submit moves
// the task to committing and the commit pipeline cleans up worktrees while
// the user believes they are sending feedback to a still-waiting task.
//
// Phase 1 (no lock): perform the slow git I/O (CommitsBehind, HasConflicts)
// for every eligible waiting task and collect the candidates.
//
// Phase 2 (under promoteMu): execute the status transitions for all collected candidates.
func (h *Handler) tryAutoSubmit(ctx context.Context) {
	if !h.AutosubmitEnabled() {
		return
	}
	if h.breakers["auto-submit"].isOpen() {
		return
	}

	// candidates is populated by Phase1 and consumed by Phase2 via closure.
	var candidates []autoSubmitCandidate

	runTwoPhase(ctx, &promoteMu, TwoPhaseWatcherConfig{
		Name: "auto-submit",
		OnPhase1Error: func(err error) {
			h.breakers["auto-submit"].recordFailure(nil, err.Error())
		},
		OnPhase2Miss: func(_ *store.Task) {
			h.incAutoimplementPhase2Miss("auto_submitter")
		},
		Phase1: func(ctx context.Context) (*store.Task, error) {
			// Scan the currently viewed workspace group's store for
			// auto-submit candidates. Other groups are left alone so their
			// in-flight tasks finish without triggering new automation.
			var allTasks []struct {
				task  store.Task
				store *store.Store
			}
			h.forCurrentStore(func(s *store.Store, _ []string) {
				tasks, err := s.ListTasks(ctx, false)
				if err != nil {
					return
				}
				for i := range tasks {
					allTasks = append(allTasks, struct {
						task  store.Task
						store *store.Store
					}{task: tasks[i], store: s})
				}
			})

			for i := range allTasks {
				t := &allTasks[i].task
				if t.Status != store.TaskStatusWaiting {
					continue
				}
				if ready, _ := h.readyToSubmit(t); !ready {
					continue
				}
				// Skip while the test agent is still running.
				if t.IsTestRun {
					continue
				}
				if len(t.WorktreePaths) == 0 || len(missingTaskWorktrees(t)) > 0 {
					continue
				}

				// Check that all worktrees are up to date and conflict-free.
				skip := false
				hasRemoteRepo := false
				for repoPath, worktreePath := range t.WorktreePaths {
					if !gitutil.IsGitRepo(repoPath) || !gitutil.HasOriginRemote(repoPath) {
						// Non-git workspace or local-only repo: no remote to be behind, no conflicts.
						continue
					}
					hasRemoteRepo = true
					if !gitutil.IsGitRepo(worktreePath) {
						skip = true
						break
					}
					n, err := h.commitsBehindCache.cachedCommitsBehind(repoPath, worktreePath)
					if err != nil {
						logger.Handler.Warn("auto-submit: check commits behind",
							"task", t.ID, "repo", repoPath, "error", err)
						skip = true
						break
					}
					if n > 0 {
						skip = true
						break
					}
					hasConflict, err := gitutil.HasConflicts(worktreePath)
					if err != nil {
						logger.Handler.Warn("auto-submit: check conflicts",
							"task", t.ID, "worktree", worktreePath, "error", err)
						skip = true
						break
					}
					if hasConflict {
						h.incAutoimplementAction("auto_submitter", "skipped_conflict")
						skip = true
						break
					}
				}
				if skip {
					continue
				}

				// Only apply the stale-fetch guard when the task has repos
				// with remotes. Local-only and non-git repos can never be
				// behind and don't need fetch protection.
				if hasRemoteRepo && t.LastFetchErrorAt != nil && time.Since(*t.LastFetchErrorAt) < constants.FetchErrorGracePeriod {
					h.incAutoimplementAction("auto_submitter", "skipped_stale_fetch")
					continue
				}

				candidates = append(candidates, autoSubmitCandidate{task: *t, store: allTasks[i].store})
			}

			if len(candidates) == 0 {
				return nil, nil
			}
			first := &candidates[0].task
			return first, nil
		},
		Phase2: func(ctx context.Context, _ *store.Task) (bool, error) {
			submitted := false
			for _, c := range candidates {
				if h.submitAutoSubmitCandidate(ctx, c) {
					submitted = true
				}
			}
			if !h.breakers["auto-submit"].isOpen() {
				h.breakers["auto-submit"].recordSuccess()
			}
			return submitted, nil
		},
	})
}

// submitAutoSubmitCandidate re-reads the candidate's fresh state and, if it is
// still an eligible waiting task with present worktrees, commits its work. It
// returns true only when it actually submitted.
//
// Phase 1 runs without promoteMu while it asks git, so in the meantime the task
// may have left waiting, lost its verdict, or come under a switch that was
// changed.
func (h *Handler) submitAutoSubmitCandidate(ctx context.Context, c autoSubmitCandidate) bool {
	ft, err := c.store.GetTask(ctx, c.task.ID)
	if err != nil || ft == nil || ft.Status != store.TaskStatusWaiting || ft.IsTestRun {
		return false
	}
	t := *ft
	if len(t.WorktreePaths) == 0 || len(missingTaskWorktrees(&t)) > 0 {
		return false
	}
	ready, untested := h.readyToSubmit(&t)
	if !ready {
		return false
	}
	logger.Handler.Info("auto-submit: completing verified waiting task", "task", t.ID)
	if untested {
		h.insertEventOrLog(ctx, t.ID, store.EventTypeSystem, map[string]string{
			"result": "Automation finishes the task without a test, because tests are switched off.",
		})
	}
	h.closeFeedbackWaitingSpan(ctx, t.ID)

	if err := c.store.UpdateTaskStatus(ctx, t.ID, store.TaskStatusCommitting); err != nil {
		logger.Handler.Error("auto-submit: update task status", "task", t.ID, "error", err)
		h.breakers["auto-submit"].recordFailure(&t.ID, err.Error())
		return false
	}
	h.insertEventOrLog(ctx, t.ID, store.EventTypeStateChange,
		store.NewStateChangeData(store.TaskStatusWaiting, store.TaskStatusCommitting, store.TriggerAutoSubmit, nil))
	h.runCommitTransition(c.store, t.ID, value(t.SessionID), store.TriggerAutoSubmit)
	h.incAutoimplementAction("auto_submitter", "submitted")
	return true
}
