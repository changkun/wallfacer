// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"

	"latere.ai/x/pkg/gitutil"
	"latere.ai/x/pkg/watcher"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// StartAutoTester subscribes to store change notifications and automatically
// triggers the test agent for waiting tasks that are untested and not behind
// the default branch tip.
func (h *Handler) StartAutoTester(ctx context.Context) {
	h.startWatcher(ctx, "auto-test", watcher.Config{
		Wake:        h.newResubscribingWakeSource(),
		Interval:    constants.AutoTestInterval,
		SettleDelay: constants.WatcherSettleDelay,
		Action:      h.tryAutoTest,
	})
}

// autoTestCandidate holds an eligible waiting task and its pre-built test prompt.
type autoTestCandidate struct {
	task       store.Task
	store      *store.Store
	testPrompt string
}

// tryAutoTest scans all waiting tasks and triggers the test agent for any
// that are untested (LastTestResult == "") and whose worktrees are not behind
// the default branch. Does nothing when auto-test is disabled.
//
// Concurrency limit: test runs have their own independent limit controlled by
// maxTestConcurrentTasks (WALLFACER_MAX_TEST_PARALLEL). Only IsTestRun
// in-progress tasks count against this limit; regular tasks are unaffected.
// The promoteMu mutex is still shared with tryAutoPromote to prevent races on
// the same task.
//
// Uses the two-phase protocol via runTwoPhase:
//
// Phase 1 (no lock): scan waiting tasks and build the full candidates list,
// performing git I/O (CommitsBehind) without holding promoteMu.
//
// Phase 2 (under promoteMu): re-read a fresh task snapshot, enforce the test
// concurrency limit, then trigger each still-eligible candidate.
func (h *Handler) tryAutoTest(ctx context.Context) {
	if !h.AutotestEnabled() {
		return
	}
	if h.breakers["auto-test"].isOpen() {
		return
	}

	// candidates is populated by Phase1 and consumed by Phase2 via closure.
	var candidates []autoTestCandidate

	runTwoPhase(ctx, &promoteMu, TwoPhaseWatcherConfig{
		Name: "auto-test",
		OnPhase1Error: func(err error) {
			h.breakers["auto-test"].recordFailure(nil, err.Error())
		},
		OnPhase2Miss: func(_ *store.Task) {
			h.incAutoimplementPhase2Miss("auto_tester")
		},
		Phase1: func(ctx context.Context) (*store.Task, error) {
			// Phase 1 (no lock): build the list of eligible candidates scoped
			// to the currently viewed workspace group. Git I/O (CommitsBehind)
			// happens here so we don't hold promoteMu during potentially slow
			// filesystem operations.
			h.forCurrentStore(func(s *store.Store, _ []string) {
				waitingTasks, err := s.ListTasksByStatus(ctx, store.TaskStatusWaiting)
				if err != nil {
					return
				}

				for i := range waitingTasks {
					t := &waitingTasks[i]
					if t.LastTestResult != "" || t.IsTestRun {
						continue
					}
					// When review supersedes the test agent for this task, skip it
					// here so the two don't both verify.
					if h.reviewSupersedesTest(t) {
						continue
					}
					if len(t.WorktreePaths) == 0 {
						continue
					}
					if len(missingTaskWorktrees(t)) > 0 {
						continue
					}

					behind := false
					for repoPath, worktreePath := range t.WorktreePaths {
						if !gitutil.IsGitRepo(repoPath) || !gitutil.HasOriginRemote(repoPath) {
							continue
						}
						n, err := h.commitsBehindCache.cachedCommitsBehind(repoPath, worktreePath)
						if err != nil {
							logger.Handler.Warn("auto-test: check commits behind",
								"task", t.ID, "repo", repoPath, "error", err)
							behind = true
							break
						}
						if n > 0 {
							behind = true
							break
						}
					}
					if behind {
						continue
					}

					implResult := ""
					if t.Result != nil {
						implResult = *t.Result
					}
					diff, err := taskDiffForAgent(ctx, t)
					if err != nil {
						logger.Handler.Warn("auto-test: read the changes", "task", t.ID, "error", err)
						continue
					}
					testPrompt := buildTestPrompt(h.runner.Prompts(), t.Prompt, t.Criteria, implResult, diff)
					candidates = append(candidates, autoTestCandidate{task: *t, store: s, testPrompt: testPrompt})
				}
			})

			if len(candidates) == 0 {
				return nil, nil
			}
			first := &candidates[0].task
			return first, nil
		},
		Phase2: func(ctx context.Context, _ *store.Task) (bool, error) {
			// Phase 2 (under promoteMu): enforce the concurrency limit and trigger.
			// Sharing promoteMu with tryAutoPromote prevents the two from racing to
			// exceed maxConcurrentTasks simultaneously.

			// Count test runners across ALL active stores.
			testInProgress := h.countGlobalTestsInProgress(ctx)

			maxTestTasks := h.maxTestConcurrentTasks()
			triggered := false

			for _, c := range candidates {
				if testInProgress >= maxTestTasks {
					logger.Handler.Info("auto-test: test concurrency limit reached, deferring remaining tests",
						"limit", maxTestTasks)
					h.incAutoimplementAction("auto_tester", "skipped_capacity")
					break
				}

				// Re-verify eligibility using fresh state from the task's store.
				ft, err := c.store.GetTask(ctx, c.task.ID)
				if err != nil || ft == nil || ft.Status != store.TaskStatusWaiting || ft.LastTestResult != "" || ft.IsTestRun {
					continue
				}
				if len(ft.WorktreePaths) == 0 || len(missingTaskWorktrees(ft)) > 0 {
					continue
				}

				logger.Handler.Info("auto-test: triggering test agent for waiting task", "task", c.task.ID)

				if err := c.store.UpdateTaskTestRun(ctx, c.task.ID, true, ""); err != nil {
					logger.Handler.Error("auto-test: update test run flag", "task", c.task.ID, "error", err)
					h.breakers["auto-test"].recordFailure(&c.task.ID, err.Error())
					continue
				}
				if err := c.store.UpdateTaskStatus(ctx, c.task.ID, store.TaskStatusInProgress); err != nil {
					logger.Handler.Error("auto-test: update task status", "task", c.task.ID, "error", err)
					h.breakers["auto-test"].recordFailure(&c.task.ID, err.Error())
					if rbErr := c.store.UpdateTaskTestRun(ctx, c.task.ID, false, ""); rbErr != nil {
						logger.Handler.Error("auto-test: rollback IsTestRun flag", "task", c.task.ID, "error", rbErr)
					}
					continue
				}
				h.closeFeedbackWaitingSpan(ctx, c.task.ID)
				h.insertEventOrLog(ctx, c.task.ID, store.EventTypeStateChange,
					store.NewStateChangeData(store.TaskStatusWaiting, store.TaskStatusInProgress, store.TriggerAutoTest, nil))

				h.runner.RunBackground(c.task.ID, c.testPrompt, "", false)
				testInProgress++
				triggered = true
				h.incAutoimplementAction("auto_tester", "tested")
			}

			if !h.breakers["auto-test"].isOpen() {
				h.breakers["auto-test"].recordSuccess()
			}
			return triggered, nil
		},
	})
}
