// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/gitutil"
	"latere.ai/x/pkg/statemachine"
	"latere.ai/x/pkg/watcher"

	wadversarial "latere.ai/x/wallfacer/internal/adversarial"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// maxConcurrentTasks returns the configured parallel task limit. Per-group
// overrides (Group.MaxParallel in workspace-groups.json) take precedence
// over the env-file default; a 0 override means "unlimited" for that group.
func (h *Handler) maxConcurrentTasks() int {
	if override, ok := h.currentGroupParallelLimit(false); ok {
		return override
	}
	return h.cachedMaxParallel.Get()
}

// maxTestConcurrentTasks returns the configured parallel test-run limit.
// Same per-group override semantics as maxConcurrentTasks.
func (h *Handler) maxTestConcurrentTasks() int {
	if override, ok := h.currentGroupParallelLimit(true); ok {
		return override
	}
	return h.cachedMaxTestParallel.Get()
}

// checkConcurrencyAndUpdateStatus acquires promoteMu, enforces the regular
// in-progress concurrency limit, and calls store.UpdateTaskStatus. It writes
// the appropriate HTTP error response and returns false on any failure;
// on success it returns true with the mutex already released.
func (h *Handler) checkConcurrencyAndUpdateStatus(w http.ResponseWriter, r *http.Request, id uuid.UUID, newStatus store.TaskStatus) bool {
	promoteMu.Lock()
	defer promoteMu.Unlock()

	regularInProgress := h.countGlobalInProgress()
	if regularInProgress >= h.maxConcurrentTasks() {
		http.Error(w, fmt.Sprintf("max concurrent tasks (%d) reached", h.maxConcurrentTasks()), http.StatusConflict)
		return false
	}
	s, ok := h.requireStore(w, r)
	if !ok {
		return false
	}
	if err := s.UpdateTaskStatus(r.Context(), id, newStatus); err != nil {
		if errors.Is(err, statemachine.ErrInvalidTransition) {
			http.Error(w, err.Error(), http.StatusBadRequest)
		} else {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return false
	}
	return true
}

// promoteMu serializes auto-promotion so two simultaneous state changes
// cannot both promote a task, exceeding the concurrency limit. It is shared
// across tryAutoPromote, tryAutoTest, tryAutoSubmit, SubmitFeedback,
// ResumeTask, SyncTask, and checkAndSyncWaitingTasks — any code path that
// transitions a task to in_progress or committing.
var promoteMu sync.Mutex

// StartAutoPromoter subscribes to store change notifications and automatically
// promotes backlog tasks to in_progress when there are fewer than
// maxConcurrentTasks running. A supplementary 60-second ticker fires
// periodically so that scheduled tasks are promoted even when no other
// state change occurs. Additionally, ensureScheduledPromoteTrigger arms a
// precise one-shot timer for the soonest scheduled task so promotion happens
// within milliseconds of the due time rather than waiting up to 60 seconds.
func (h *Handler) StartAutoPromoter(ctx context.Context) {
	h.startWatcher(ctx, "auto-promote", watcher.Config{
		Wake:     h.newResubscribingWakeSource(),
		Interval: constants.AutoPromoteInterval,
		Action:   h.tryAutoPromote,
		Shutdown: func() {
			h.scheduledPromoteMu.Lock()
			if h.scheduledPromoteTimer != nil {
				h.scheduledPromoteTimer.Stop()
			}
			h.scheduledPromoteMu.Unlock()
		},
	})
}

// ensureScheduledPromoteTrigger arms (or re-arms) a one-shot timer so that
// tryAutoPromote is called at precisely the moment the soonest scheduled task
// becomes due. If due is already in the past the timer is not set (the current
// tryAutoPromote call handles it). Any existing timer is replaced so that we
// always fire at the earliest due time.
func (h *Handler) ensureScheduledPromoteTrigger(ctx context.Context, due time.Time) {
	delay := time.Until(due)
	if delay <= 0 {
		return // already due; current tryAutoPromote call handles it
	}
	h.scheduledPromoteMu.Lock()
	defer h.scheduledPromoteMu.Unlock()
	if h.scheduledPromoteTimer != nil {
		if !h.scheduledPromoteTimer.Stop() {
			select {
			case <-h.scheduledPromoteTimer.C:
			default:
			}
		}
	}
	h.scheduledPromoteTimer = time.AfterFunc(delay, func() {
		h.goBackground("scheduled-promote", func() { h.tryAutoPromote(ctx) })
	})
}

// retryableCategories lists FailureCategory values that represent transient
// infrastructure errors that are safe to retry automatically.
var retryableCategories = map[store.FailureCategory]bool{
	store.FailureCategoryContainerCrash: true,
	store.FailureCategoryWorktree:       true,
	store.FailureCategorySyncError:      true,
}

// StartAutoRetrier subscribes to store change notifications and automatically
// retries tasks that failed with a transient infrastructure error category.
// It also runs a recovery scan on startup to pick up any failed tasks that
// may have been missed while the server was down.
func (h *Handler) StartAutoRetrier(ctx context.Context) {
	retryAll := func(ctx context.Context) {
		h.forCurrentStore(func(s *store.Store, _ []string) {
			failed, _ := s.ListTasksByStatus(ctx, store.TaskStatusFailed)
			for _, t := range failed {
				h.tryAutoRetry(ctx, s, t)
			}
		})
	}
	h.startWatcher(ctx, "auto-retry", watcher.Config{
		Wake:   h.newResubscribingWakeSource(),
		Init:   retryAll,
		Action: retryAll,
	})
}

// taskReachable reports whether target is reachable from start by following
// DependsOn edges (i.e., target is a transitive dependency of start).
// Used to detect cycles before accepting a new dependency edge.
func taskReachable(taskList []store.Task, start, target uuid.UUID) bool {
	adj := make(map[uuid.UUID][]uuid.UUID, len(taskList))
	for _, t := range taskList {
		for _, s := range t.DependsOn {
			if id, err := uuid.Parse(s); err == nil {
				adj[t.ID] = append(adj[t.ID], id)
			}
		}
	}
	return taskReachableInAdj(adj, start, target)
}

// taskReachableInAdj reports whether target is reachable from start by following
// edges in the provided adjacency map (task → its dependencies).
// Used by BatchCreateTasks for full-graph cycle detection.
func taskReachableInAdj(adj map[uuid.UUID][]uuid.UUID, start, target uuid.UUID) bool {
	visited := make(map[uuid.UUID]bool)
	var dfs func(uuid.UUID) bool
	dfs = func(cur uuid.UUID) bool {
		if cur == target {
			return true
		}
		if visited[cur] {
			return false
		}
		visited[cur] = true
		return slices.ContainsFunc(adj[cur], dfs)
	}
	return dfs(start)
}

// autoPromoteCandidate holds a task eligible for auto-promotion and whether it
// is a resume (waiting task with failed-test feedback) vs a fresh backlog promote.
// Populated by Phase 1 and consumed by Phase 2 of the two-phase protocol.
type autoPromoteCandidate struct {
	task     store.Task
	store    *store.Store // the store that owns this task
	isResume bool
	feedback string
}

// tryAutoPromote checks if there is capacity to run more tasks and promotes
// backlog tasks up to the concurrency limit in a single pass.
// When autoimplement is disabled, no promotion happens.
//
// Concurrency design: two-phase protocol via runTwoPhase.
//
// Phase 1 (no lock): call store.ListTasksByStatus, compute the regular in-progress
// count, and collect all eligible candidates. AreDependenciesSatisfied may do
// disk I/O here; we must not hold promoteMu during these potentially slow
// operations so that a concurrent tryAutoPromote call (or tryAutoTest) can
// proceed in parallel.
//
// Phase 2 (under promoteMu): re-count to pick up any state changes that
// happened during Phase 1, re-check capacity, then promote all candidates
// that still fit within the concurrency limit.
func (h *Handler) tryAutoPromote(ctx context.Context) {
	if !h.AutoimplementEnabled() {
		return
	}
	if h.breakers["auto-promote"].isOpen() {
		return
	}

	// candidates is populated by Phase1 and consumed by Phase2 via closure.
	var candidates []autoPromoteCandidate

	runTwoPhase(ctx, &promoteMu, TwoPhaseWatcherConfig{
		Name: "auto-promote",
		OnPhase1Error: func(err error) {
			h.breakers["auto-promote"].recordFailure(nil, err.Error())
		},
		Phase1: func(ctx context.Context) (*store.Task, error) {
			// Phase 1 (no lock): build candidate list without holding promoteMu.
			// Scan ALL active stores for eligible tasks.

			// Check for auto-resume candidates first (waiting tasks with failed test feedback).
			// Automation is scoped to the currently viewed workspace group.
			h.forCurrentStore(func(s *store.Store, _ []string) {
				waitingTasks, err := s.ListTasksByStatus(ctx, store.TaskStatusWaiting)
				if err != nil {
					return
				}
				for i := range waitingTasks {
					t := &waitingTasks[i]
					if t.IsTestRun || t.PendingTestFeedback == "" || t.LastTestResult != "fail" {
						continue
					}
					if t.SessionID == nil || *t.SessionID == "" {
						continue
					}
					if t.TestFailCount >= constants.MaxTestFailRetries {
						logger.Handler.Info("auto-promote: skipping task — test fail cap reached",
							"task", t.ID, "test_fail_count", t.TestFailCount, "max", constants.MaxTestFailRetries)
						continue
					}
					candidates = append(candidates, autoPromoteCandidate{
						task:     *t,
						store:    s,
						isResume: true,
						feedback: t.PendingTestFeedback,
					})
				}
			})

			// Check available capacity for backlog promotion (global count).
			regularInProgress := h.countGlobalInProgress()
			availableSlots := h.maxConcurrentTasks() - regularInProgress
			if availableSlots <= 0 && len(candidates) == 0 {
				h.incAutoimplementAction("auto_promoter", "skipped_capacity")
				return nil, nil
			}

			if availableSlots > 0 {
				type cpCandidate struct {
					task  store.Task
					store *store.Store
					score int
				}
				var cpCandidates []cpCandidate
				var nextScheduled *time.Time
				h.forCurrentStore(func(s *store.Store, _ []string) {
					backlogTasks, err := s.ListTasksByStatus(ctx, store.TaskStatusBacklog)
					if err != nil {
						return
					}
					for i := range backlogTasks {
						t := &backlogTasks[i]
						// Skip task-kinds that the auto-promoter must not touch:
						// routine cards are schedule templates driven by the
						// routine engine rather than the board lifecycle.
						if t.IsRoutine() {
							continue
						}
						if t.ScheduledAt != nil && time.Now().Before(*t.ScheduledAt) {
							h.incAutoimplementAction("auto_promoter", "skipped_scheduled")
							if nextScheduled == nil || t.ScheduledAt.Before(*nextScheduled) {
								nextScheduled = t.ScheduledAt
							}
							continue
						}
						satisfied, err := s.AreDependenciesSatisfied(ctx, t.ID)
						if err != nil || !satisfied {
							h.incAutoimplementAction("auto_promoter", "skipped_dependency")
							continue
						}
						if locked, threadID := h.isTaskLockedByAgent(t.ID.String()); locked {
							h.incAutoimplementAction("auto_promoter", "skipped_locked")
							logger.Handler.Debug("auto-promote: skipping locked task",
								"task", t.ID, "thread", threadID)
							continue
						}
						cpCandidates = append(cpCandidates, cpCandidate{task: *t, store: s})
					}
					// Score all candidates in one batch: CriticalPathScores
					// builds the reverse-dependency graph once rather than once
					// per candidate.
					ids := make([]uuid.UUID, len(cpCandidates))
					for i := range cpCandidates {
						ids[i] = cpCandidates[i].task.ID
					}
					scores := s.CriticalPathScores(ids)
					for i := range cpCandidates {
						cpCandidates[i].score = scores[cpCandidates[i].task.ID]
					}
				})
				// Arm a precise timer for the soonest scheduled task so it is
				// promoted within milliseconds of its due time rather than waiting
				// for the next 60-second ticker tick.
				if nextScheduled != nil {
					h.ensureScheduledPromoteTrigger(ctx, *nextScheduled)
				}
				if len(cpCandidates) > 0 {
					slices.SortFunc(cpCandidates, func(a, b cpCandidate) int {
						if c := cmp.Compare(b.score, a.score); c != 0 {
							return c
						}
						if c := cmp.Compare(a.task.Position, b.task.Position); c != 0 {
							return c
						}
						return a.task.CreatedAt.Compare(b.task.CreatedAt)
					})
					for _, cp := range cpCandidates {
						if availableSlots <= 0 {
							break
						}
						candidates = append(candidates, autoPromoteCandidate{task: cp.task, store: cp.store})
						availableSlots--
					}
				}
			}

			if len(candidates) == 0 {
				return nil, nil
			}
			// Return first candidate as signal that there is at least one eligible task.
			return &candidates[0].task, nil
		},
		AfterPhase1: h.testPhase1Done,
		OnPhase2Miss: func(_ *store.Task) {
			h.incAutoimplementPhase2Miss("auto_promoter")
		},
		Phase2: func(ctx context.Context, _ *store.Task) (bool, error) {
			// Phase 2 (under promoteMu): process all collected candidates.
			promoted := false

			for _, c := range candidates {
				if c.isResume {
					// Auto-resume: re-verify eligibility with fresh state.
					freshTask, err := c.store.GetTask(ctx, c.task.ID)
					if err != nil || freshTask == nil {
						continue
					}
					if freshTask.Status != store.TaskStatusWaiting || freshTask.IsTestRun || freshTask.LastTestResult != "fail" || freshTask.PendingTestFeedback == "" {
						continue
					}
					if freshTask.SessionID == nil || *freshTask.SessionID == "" {
						continue
					}
					if freshTask.TestFailCount >= constants.MaxTestFailRetries {
						logger.Handler.Info("auto-promote: test fail cap reached, stopping auto-resume",
							"task", freshTask.ID, "test_fail_count", freshTask.TestFailCount)
						h.insertEventOrLog(ctx, freshTask.ID, store.EventTypeSystem, map[string]string{
							"result": fmt.Sprintf("Auto-resume halted: %d consecutive test failures (cap: %d). Manual feedback required to continue.", freshTask.TestFailCount, constants.MaxTestFailRetries),
						})
						continue
					}

					logger.Handler.Info("auto-promote: resuming waiting task from failed test feedback",
						"task", freshTask.ID)
					if err := h.resumeWaitingTaskWithFeedbackLocked(ctx, freshTask, freshTask.PendingTestFeedback, store.TriggerFeedback, "Autoimplement: resuming task with failed test feedback."); err != nil {
						logger.Handler.Error("auto-promote resume failed test feedback", "task", freshTask.ID, "error", err)
						h.breakers["auto-promote"].recordFailure(&freshTask.ID, err.Error())
						continue
					}
					h.incAutoimplementAction("auto_promoter", "resumed_failed_test")
					h.breakers["auto-promote"].recordSuccess()
					promoted = true
					continue
				}

				// Backlog promotion: re-verify capacity with a fresh count (global).
				// Re-read in-progress count each iteration; prior iterations may
				// have promoted tasks, increasing the count.
				freshInProgress := h.countGlobalInProgress()
				if freshInProgress >= h.maxConcurrentTasks() {
					h.incAutoimplementAction("auto_promoter", "skipped_capacity")
					break
				}

				// Abort promotion when the container runtime is known-unavailable.
				// Without this guard, slot openings caused by failures would trigger
				// back-to-back promotions that all immediately fail, cascading across
				// every backlog task.
				if !h.runner.ContainerCircuitAllow() {
					logger.Handler.Warn("auto-promote skipped: container circuit breaker open")
					break
				}

				// Re-check under the Phase-2 lock: a plan turn may have started
				// between Phase 1 and Phase 2 and pinned this task.
				if locked, threadID := h.isTaskLockedByAgent(c.task.ID.String()); locked {
					h.incAutoimplementAction("auto_promoter", "skipped_locked")
					logger.Handler.Debug("auto-promote Phase 2: skipping locked task",
						"task", c.task.ID, "thread", threadID)
					continue
				}

				logger.Handler.Info("auto-promoting backlog task",
					"task", c.task.ID, "position", c.task.Position,
					"in_progress", freshInProgress)

				if err := c.store.UpdateTaskStatus(ctx, c.task.ID, store.TaskStatusInProgress); err != nil {
					logger.Handler.Error("auto-promote status update", "task", c.task.ID, "error", err)
					h.breakers["auto-promote"].recordFailure(&c.task.ID, err.Error())
					continue
				}
				h.incAutoimplementAction("auto_promoter", "promoted")
				h.insertEventOrLog(ctx, c.task.ID, store.EventTypeStateChange,
					store.NewStateChangeData(store.TaskStatusBacklog, store.TaskStatusInProgress, store.TriggerAutoPromote, nil))
				h.cascadeArchiveThreadsForTask(c.task.ID.String())

				sessionID := ""
				if !c.task.FreshStart && c.task.SessionID != nil {
					sessionID = *c.task.SessionID
				}
				h.runner.RunBackground(c.task.ID, c.task.Prompt, sessionID, false)
				h.breakers["auto-promote"].recordSuccess()
				promoted = true
			}

			return promoted, nil
		},
	})
}

// tryAutoRetry puts a failed task back in the backlog when a retry can help:
// its failure is of a passing kind, retries are left, and, after a crash,
// agents can be started at all.
func (h *Handler) tryAutoRetry(ctx context.Context, s *store.Store, task store.Task) {
	if !retryableCategories[task.FailureCategory] || h.breakers["auto-retry"].isOpen() {
		return
	}
	suppressed := ""
	switch {
	case task.AutoRetryCount >= constants.MaxAutoRetries:
		suppressed = "suppressed_max_count"
	case !store.IsAutoRetryEligible(task, task.FailureCategory):
		suppressed = "suppressed_budget"
	case task.FailureCategory == store.FailureCategoryContainerCrash && !h.runner.ContainerCircuitAllow():
		suppressed = "suppressed_circuit"
	}
	if suppressed != "" {
		logger.Handler.Info("failed task is not retried", "task", task.ID, "reason", suppressed,
			"category", task.FailureCategory, "auto_retry_count", task.AutoRetryCount)
		h.incAutoimplementAction("auto_retrier", suppressed)
		return
	}
	if err := s.AutoRetryTask(ctx, task.ID); err != nil {
		if errors.Is(err, store.ErrNoAutoRetryLeft) {
			return // the task changed since it was listed
		}
		logger.Handler.Error("auto-retry reset failed", "task", task.ID, "error", err)
		h.breakers["auto-retry"].recordFailure(&task.ID, err.Error())
		return
	}
	h.incAutoimplementAction("auto_retrier", "retried")
	h.breakers["auto-retry"].recordSuccess()
	h.insertEventOrLog(ctx, task.ID, store.EventTypeStateChange,
		store.NewStateChangeData(store.TaskStatusFailed, store.TaskStatusBacklog, store.TriggerAutoRetry, map[string]string{
			"failure_category": string(task.FailureCategory),
		}))
}

// StartWaitingSyncWatcher starts a background goroutine that periodically
// checks all waiting tasks and automatically syncs any whose worktrees have
// fallen behind the default branch.
func (h *Handler) StartWaitingSyncWatcher(ctx context.Context) {
	h.startWatcher(ctx, "waiting-sync", watcher.Config{
		Interval: constants.WaitingSyncInterval,
		Action:   h.checkAndSyncWaitingTasks,
	})
}

// checkAndSyncWaitingTasks inspects every waiting task that has worktrees. If
// any worktree is behind the default branch it automatically transitions the
// task to in_progress and triggers SyncWorktrees, exactly as if the user had
// clicked the "Sync" button.
//
// Sync operations are lightweight host-side git rebases — they do not launch
// containers and therefore bypass the regular task capacity check. This ensures
// waiting tasks stay up to date even when the board is running at full capacity.
//
// Shared cache design: this watcher, tryAutoTest, and tryAutoSubmit all call
// CommitsBehind for every waiting task on 30-second tickers. h.commitsBehindCache
// deduplicates those calls (TTL=20s) so all three watchers share a single
// post-fetch result per (repoPath, worktreePath) within each polling window.
// checkAndSyncWaitingTasks always invalidates the cache entry before calling
// CommitsBehind so the result reflects the just-fetched remote refs.
func (h *Handler) checkAndSyncWaitingTasks(ctx context.Context) {
	if !h.AutosyncEnabled() {
		return
	}
	if h.breakers["auto-sync"].isOpen() {
		return
	}

	type syncCandidate struct {
		task  store.Task
		store *store.Store
	}
	var syncCandidates []syncCandidate

	h.forCurrentStore(func(s *store.Store, _ []string) {
		tasks, err := s.ListTasksByStatus(ctx, store.TaskStatusWaiting)
		if err != nil {
			return
		}
		for i := range tasks {
			t := &tasks[i]
			if len(t.WorktreePaths) == 0 {
				continue
			}

			behind := false
			fetchFailed := false
			for repoPath, worktreePath := range t.WorktreePaths {
				if !gitutil.IsGitRepo(repoPath) || !gitutil.HasOriginRemote(repoPath) {
					continue
				}
				if _, err := os.Stat(worktreePath); err != nil {
					continue
				}
				if !gitutil.IsGitRepo(worktreePath) {
					continue
				}
				if fetchErr := gitutil.FetchOrigin(repoPath); fetchErr != nil {
					logger.Handler.Warn("auto-sync: git fetch failed; skipping CommitsBehind for this task",
						"task", t.ID, "repo", repoPath, "error", fetchErr)
					if recErr := s.RecordFetchFailure(ctx, t.ID, fetchErr.Error()); recErr != nil {
						logger.Handler.Warn("auto-sync: record fetch failure",
							"task", t.ID, "error", recErr)
					}
					fetchFailed = true
					break
				}
				h.commitsBehindCache.invalidate(repoPath, worktreePath)
				n, err := h.commitsBehindCache.cachedCommitsBehind(repoPath, worktreePath)
				if err != nil {
					logger.Handler.Warn("auto-sync: check commits behind",
						"task", t.ID, "repo", repoPath, "error", err)
					continue
				}
				if n > 0 {
					behind = true
					break
				}
			}
			if fetchFailed {
				continue
			}
			if err := s.ClearFetchFailure(ctx, t.ID); err != nil {
				logger.Handler.Warn("auto-sync: clear fetch failure", "task", t.ID, "error", err)
			}
			if behind {
				unfinished, err := unfinishedInWorktrees(ctx, t)
				if err != nil {
					logger.Handler.Warn("auto-sync: check for an unfinished git operation", "task", t.ID, "error", err)
				}
				if err != nil || unfinished {
					continue
				}
				syncCandidates = append(syncCandidates, syncCandidate{task: *t, store: s})
			}
		}
	})

	for _, sc := range syncCandidates {
		t := &sc.task
		logger.Handler.Info("auto-sync: waiting task behind default branch, syncing",
			"task", t.ID)

		promoteMu.Lock()
		freshTask, freshErr := sc.store.GetTask(ctx, t.ID)
		if freshErr != nil || freshTask == nil || freshTask.Status != store.TaskStatusWaiting {
			promoteMu.Unlock()
			continue
		}
		if err := sc.store.UpdateTaskStatus(ctx, t.ID, store.TaskStatusInProgress); err != nil {
			promoteMu.Unlock()
			logger.Handler.Error("auto-sync: update task status", "task", t.ID, "error", err)
			h.breakers["auto-sync"].recordFailure(&t.ID, err.Error())
			continue
		}
		h.incAutoimplementAction("sync_watcher", "synced")
		h.insertEventOrLog(ctx, t.ID, store.EventTypeStateChange,
			store.NewStateChangeData(store.TaskStatusWaiting, store.TaskStatusInProgress, store.TriggerSync, nil))
		h.insertEventOrLog(ctx, t.ID, store.EventTypeSystem, map[string]string{
			"result": "Auto-syncing: worktree is behind the default branch.",
		})

		sessionID := ""
		if t.SessionID != nil {
			sessionID = *t.SessionID
		}
		h.diffCache.invalidate(t.ID)
		for repoPath, worktreePath := range t.WorktreePaths {
			h.commitsBehindCache.invalidate(repoPath, worktreePath)
		}
		taskID := t.ID
		worktreePaths := t.WorktreePaths
		promoteMu.Unlock()
		h.runner.SyncWorktreesBackground(taskID, sessionID, store.TaskStatusWaiting, func() {
			h.diffCache.invalidate(taskID)
			for repoPath, worktreePath := range worktreePaths {
				h.commitsBehindCache.invalidate(repoPath, worktreePath)
			}
		})
	}
	if !h.breakers["auto-sync"].isOpen() {
		h.breakers["auto-sync"].recordSuccess()
	}
}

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
					testPrompt := buildTestPrompt(t.Prompt, t.Criteria, implResult, diff)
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
				h.insertEventOrLog(ctx, c.task.ID, store.EventTypeSystem, map[string]string{
					"result": "Auto-test: triggering test verification agent.",
				})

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
	task              store.Task
	store             *store.Store
	naturallyComplete bool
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
				// Determine eligibility. When review supersedes the test agent
				// (review enabled + the task has a session), the gate is a clean
				// review verdict; the test-pass and natural-complete shortcuts do
				// not apply — review must clear the task first.
				reviewGate := h.reviewSupersedesTest(t)
				var tested, naturallyComplete bool
				if reviewGate {
					tested = t.ReviewOutcome == store.ReviewClean
				} else {
					// (a) Passed verification ("pass").
					// (b) Naturally completed (stop_reason="end_turn") and not yet tested,
					//     but only when auto-test is off — otherwise let auto-test run first.
					// Tasks that failed testing are never auto-submitted.
					tested = t.LastTestResult == "pass"
					naturallyComplete = t.StopReason != nil && *t.StopReason == "end_turn" && t.LastTestResult == "" && !h.AutotestEnabled()
				}
				if !tested && !naturallyComplete {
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

				candidates = append(candidates, autoSubmitCandidate{task: *t, store: allTasks[i].store, naturallyComplete: naturallyComplete})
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
// still an eligible waiting task with present worktrees, submits it (commit
// pipeline when a session exists, otherwise direct to done). It returns true
// only when it actually submitted.
//
// The re-fetch is essential: Phase 1 runs without promoteMu while doing slow
// git I/O, so a candidate may have left waiting in the meantime (user resume,
// auto-test promotion). Acting on the stale Phase-1 snapshot could force a
// no-longer-waiting task to done via ForceUpdateTaskStatus, which bypasses the
// state machine. This mirrors the auto-promote / auto-test watchers, which also
// re-read fresh state before acting.
func (h *Handler) submitAutoSubmitCandidate(ctx context.Context, c autoSubmitCandidate) bool {
	ft, err := c.store.GetTask(ctx, c.task.ID)
	if err != nil || ft == nil || ft.Status != store.TaskStatusWaiting || ft.IsTestRun {
		return false
	}
	t := *ft
	if len(t.WorktreePaths) == 0 || len(missingTaskWorktrees(&t)) > 0 {
		return false
	}
	logger.Handler.Info("auto-submit: completing verified waiting task", "task", t.ID)
	autoSubmitMsg := "Auto-submit: task verified with passing tests, up to date, and no conflicts."
	if c.naturallyComplete {
		autoSubmitMsg = "Auto-submit: task naturally completed, up to date, and no conflicts."
	}
	h.insertEventOrLog(ctx, t.ID, store.EventTypeSystem, map[string]string{
		"result": autoSubmitMsg,
	})
	h.closeFeedbackWaitingSpan(ctx, t.ID)

	if t.SessionID != nil && *t.SessionID != "" {
		if err := c.store.UpdateTaskStatus(ctx, t.ID, store.TaskStatusCommitting); err != nil {
			logger.Handler.Error("auto-submit: update task status", "task", t.ID, "error", err)
			h.breakers["auto-submit"].recordFailure(&t.ID, err.Error())
			return false
		}
		h.insertEventOrLog(ctx, t.ID, store.EventTypeStateChange,
			store.NewStateChangeData(store.TaskStatusWaiting, store.TaskStatusCommitting, store.TriggerAutoSubmit, nil))
		h.runCommitTransition(c.store, t.ID, *t.SessionID, store.TriggerAutoSubmit, "auto-submit: commit failed: ")
	} else {
		// No session — skip commit pipeline. Stop the worker directly.
		h.runner.StopTaskWorker(t.ID)
		if err := c.store.ForceUpdateTaskStatus(ctx, t.ID, store.TaskStatusDone); err != nil {
			logger.Handler.Error("auto-submit: update task status to done", "task", t.ID, "error", err)
			h.breakers["auto-submit"].recordFailure(&t.ID, err.Error())
			return false
		}
		h.insertEventOrLog(ctx, t.ID, store.EventTypeStateChange,
			store.NewStateChangeData(store.TaskStatusWaiting, store.TaskStatusDone, store.TriggerAutoSubmit, nil))
	}
	h.incAutoimplementAction("auto_submitter", "submitted")
	return true
}

// StartAutoReview subscribes to store change notifications and fires tryAutoReview
// each tick so review verification runs automatically for waiting tasks when the
// toggle is enabled.
func (h *Handler) StartAutoReview(ctx context.Context) {
	h.startWatcher(ctx, "auto-review", watcher.Config{
		Wake:        h.newResubscribingWakeSource(),
		Interval:    constants.AutoTestInterval, // same cadence as the auto-tester
		SettleDelay: constants.WatcherSettleDelay,
		Action:      h.tryAutoReview,
	})
}

// maxConcurrentReview caps how many review verification runs may execute at once
// across all tasks. Review runs are multi-round, multi-agent, and untracked by
// the regular task concurrency limits, so they get their own conservative cap.
const maxConcurrentReview = 2

// beginReview reserves an in-flight slot for an review run on the given task. It
// returns false when the task already has a run in flight or the global
// maxConcurrentReview cap is reached. The dedup is essential: ReviewOutcome is
// only written when a run finishes, so without this guard a multi-minute run
// would be re-launched on every watcher tick. Callers that get true MUST call
// endReview when the run completes.
func (h *Handler) beginReview(id uuid.UUID) bool {
	h.reviewMu.Lock()
	defer h.reviewMu.Unlock()
	if _, running := h.reviewInFlight[id]; running {
		return false
	}
	if len(h.reviewInFlight) >= maxConcurrentReview {
		return false
	}
	h.reviewInFlight[id] = struct{}{}
	return true
}

// endReview releases the in-flight slot reserved by beginReview.
func (h *Handler) endReview(id uuid.UUID) {
	h.reviewMu.Lock()
	delete(h.reviewInFlight, id)
	h.reviewMu.Unlock()
}

// reviewSupersedesTest reports whether review replaces the test agent for this task:
// review is enabled and the task has a session review can fork from. Used to skip
// auto-test for the task and to gate auto-submit on the review verdict instead of
// the test verdict. Non-session tasks fall back to the test agent.
func (h *Handler) reviewSupersedesTest(t *store.Task) bool {
	return h.ReviewEnabled() && t.SessionID != nil && *t.SessionID != ""
}

// isReviewRunning reports whether an review verification run is currently executing
// for the task. This is the authoritative "running" signal (the real-time
// in-flight set), independent of on-disk artifacts.
func (h *Handler) isReviewRunning(id uuid.UUID) bool {
	h.reviewMu.Lock()
	defer h.reviewMu.Unlock()
	_, ok := h.reviewInFlight[id]
	return ok
}

// reviewCandidate pairs a waiting task with the store that owns it, captured at
// scan time. The owning store is threaded through to the completion write so a
// workspace-group switch during the multi-minute run cannot redirect the
// result to a different store (which would silently drop it).
type reviewCandidate struct {
	task  store.Task
	store *store.Store
}

// tryAutoReview scans all waiting tasks that have a SessionID and have not yet
// an outcome of a review, then fires a goroutine for
// each that is not already running and fits within maxConcurrentReview. Does
// nothing when review is disabled or its circuit breaker is open.
func (h *Handler) tryAutoReview(ctx context.Context) {
	if !h.ReviewEnabled() {
		return
	}
	if h.breakers["auto-review"].isOpen() {
		return
	}

	var candidates []reviewCandidate
	h.forCurrentStore(func(s *store.Store, _ []string) {
		for _, t := range s.ListWaitingTasksWithSession(ctx) {
			candidates = append(candidates, reviewCandidate{task: t, store: s})
		}
	})

	for _, c := range candidates {
		if !h.beginReview(c.task.ID) {
			continue
		}
		h.goBackground("review", func() {
			defer h.endReview(c.task.ID)
			if err := h.runReview(ctx, c.store, c.task); err != nil {
				logger.Handler.Warn("review: verification run failed",
					"task", c.task.ID, "error", err)
			}
		})
	}
}

// reviewForkCount is the number of independent critic forks per run.
// reviewMaxRounds is the per-fork round cap. reviewCostCap is the soft token budget.
// These are the minimum-cost floor, not a recommended depth: one fork (a single
// actor/critic pair, Claude-only — the second {Claude, Codex} fork is opt-in) and
// the shortest meaningful debate. Review alternates roles by round parity (odd =
// critic, even = proposer), so 3 rounds is one full cycle: attack, rebuttal,
// re-assessment. Fewer would never let the critic see the rebuttal, leaving a
// fixed attack spuriously "unresolved" — which the supersede-test barrier then
// parks for human review. Users expand depth via env (WALLFACER_REVIEW_FORKS /
// _ROUNDS / _COST_CAP) or the Execution settings tab.
const (
	reviewForkCount = 1
	reviewMaxRounds = 3
	reviewCostCap   = 50000
)

// reviewProposerHarness and reviewCriticHarnessIDs are the single source of truth
// for which harnesses drive review's roles. NewHandler builds the verifier from
// them and the transcript endpoint reports them as the run config, so the two
// never drift. The proposer is always Claude (fork-session is Claude-native);
// critics rotate the listed harnesses by fork index for perspective diversity.
const reviewProposerHarness = harness.Claude

var reviewCriticHarnessIDs = []harness.ID{harness.Claude, harness.Codex}

// reviewCriticHarnessNames returns the critic rotation as display strings.
func reviewCriticHarnessNames() []string {
	out := make([]string, len(reviewCriticHarnessIDs))
	for i, id := range reviewCriticHarnessIDs {
		out[i] = string(id)
	}
	return out
}

// reviewTuning returns the fork count, max rounds, and token cost cap for an review
// run, applying env overrides over the conservative defaults. A missing or
// non-positive env value keeps the default.
func (h *Handler) reviewTuning() (forks, rounds, costCap int) {
	forks, rounds, costCap = reviewForkCount, reviewMaxRounds, reviewCostCap
	cfg, err := envconfig.Parse(h.envFile)
	if err != nil {
		return forks, rounds, costCap
	}
	if cfg.ReviewForkCount > 0 {
		forks = cfg.ReviewForkCount
	}
	if cfg.ReviewMaxRounds > 0 {
		rounds = cfg.ReviewMaxRounds
	}
	if cfg.ReviewCostCap > 0 {
		costCap = cfg.ReviewCostCap
	}
	return forks, rounds, costCap
}

// primaryWorktree returns the task's worktree path chosen deterministically
// (lexicographically smallest), so a multi-repo run picks the same cwd on
// every tick instead of a random map-iteration entry.
func primaryWorktree(worktreePaths map[string]string) string {
	if len(worktreePaths) == 0 {
		return ""
	}
	return slices.Min(slices.Collect(maps.Values(worktreePaths)))
}

// reviewEndFile is the minimal subset of review's session end.json that carries
// the aggregate token usage (over proposer + critics). Mirrors review's
// state.EndFile.Stats schema; only the fields we attribute are decoded.
type reviewEndFile struct {
	Stats struct {
		TokenUsage *struct {
			Input       int `json:"input_tokens"`
			Output      int `json:"output_tokens"`
			CacheRead   int `json:"cache_read_input_tokens"`
			CacheCreate int `json:"cache_creation_input_tokens"`
		} `json:"token_usage"`
	} `json:"stats"`
}

// readReviewUsage reads the token breakdown from <sessionDir>/end.json, the
// artifact review writes at the end of a run. Returns a zero TaskUsage (no tokens)
// when the file is missing or unparseable — cost is attributed separately by
// the caller, so a missing end.json degrades to cost-only attribution.
func readReviewUsage(sessionDir string) store.TaskUsage {
	if sessionDir == "" {
		return store.TaskUsage{}
	}
	b, err := os.ReadFile(filepath.Join(sessionDir, "end.json"))
	if err != nil {
		return store.TaskUsage{}
	}
	var ef reviewEndFile
	if err := json.Unmarshal(b, &ef, jsonopt.Read); err != nil || ef.Stats.TokenUsage == nil {
		return store.TaskUsage{}
	}
	return store.TaskUsage{
		InputTokens:          ef.Stats.TokenUsage.Input,
		OutputTokens:         ef.Stats.TokenUsage.Output,
		CacheReadInputTokens: ef.Stats.TokenUsage.CacheRead,
		CacheCreationTokens:  ef.Stats.TokenUsage.CacheCreate,
	}
}

// reviewUsageNonZero reports whether a TaskUsage carries any spend worth recording.
func reviewUsageNonZero(u store.TaskUsage) bool {
	return u.InputTokens > 0 || u.OutputTokens > 0 || u.CacheReadInputTokens > 0 ||
		u.CacheCreationTokens > 0 || u.CostUSD > 0
}

// reviewStateDir returns the .review state directory for a run. It lives beside the
// worktree in the shared per-task dir (<worktreesDir>/<taskID>/.review), not
// inside it, so debate scratch is never staged by `git add -A`, never appears
// in the diff of the task, and is cleaned up with the task's worktree dir.
func reviewStateDir(worktreePath string) string {
	if worktreePath == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(worktreePath), ".review")
}

// runReview executes one review adversarial verification run for a task and
// persists the result onto the given store (captured at scan time so a group
// switch mid-run cannot redirect the write). The task must have a non-nil
// SessionID and at least one worktree path. Returns nil on success; on error
// the review is stored as not finished and waits for a person to ask again.
func (h *Handler) runReview(ctx context.Context, s *store.Store, t store.Task) error {
	if t.SessionID == nil || *t.SessionID == "" {
		return nil
	}
	if len(t.WorktreePaths) == 0 {
		return nil
	}

	cwd := primaryWorktree(t.WorktreePaths)
	diff, diffErr := taskDiffForAgent(ctx, &t)

	forks, rounds, costCap := h.reviewTuning()

	input := wadversarial.VerifyInput{
		TaskPrompt:    t.Prompt,
		Criteria:      t.Criteria, // anchors critics to the same acceptance bar as the test agent
		SessionID:     *t.SessionID,
		DiffPatch:     diff,
		Cwd:           cwd,
		StateDir:      reviewStateDir(cwd),
		ForkCount:     forks,
		MaxRounds:     rounds,
		CostCapTokens: costCap,
	}

	// Surface the run on the task timeline so a manual or auto trigger gives
	// immediate, visible feedback (the run itself takes minutes in the
	// background; without this the UI looks inert until it finishes).
	h.insertEventOrLog(ctx, t.ID, store.EventTypeSystem, map[string]string{
		"result": fmt.Sprintf("Review: adversarial verification started (%d critics, up to %d rounds).", forks, rounds),
	})

	var result *wadversarial.VerifyResult
	err := diffErr
	if err == nil {
		result, err = h.verifier.Verify(ctx, input)
	}
	if ctx.Err() != nil {
		// The server is stopping. The review has no outcome, so the next start
		// picks the task up again.
		return ctx.Err()
	}
	if err != nil {
		h.breakers["auto-review"].recordFailure(&t.ID, err.Error())
		h.insertEventOrLog(ctx, t.ID, store.EventTypeSystem, map[string]string{
			"result": "Review: not finished: " + err.Error(),
		})
		if sErr := h.storeUnfinishedReview(ctx, s, t.ID, reviewFailed, ""); sErr != nil {
			return errors.Join(err, sErr)
		}
		return err
	}
	h.breakers["auto-review"].recordSuccess()
	if result == nil {
		// Verifier skipped (e.g., no session). Do not mark as run.
		return nil
	}

	// Attribute the run's complete usage to the task so review spend shows in the
	// usage breakdown instead of being untracked. Tokens come from review's
	// session end.json (the aggregate over proposer + critics); cost is the USD
	// review reports. This runs before the still-waiting guard because the spend
	// happened regardless of whether the result is persisted below.
	usage := readReviewUsage(result.SessionDir)
	usage.CostUSD = result.USD
	if reviewUsageNonZero(usage) {
		if uErr := s.AccumulateSubAgentUsage(ctx, t.ID, store.SandboxActivityReview, usage); uErr != nil {
			logger.Handler.Warn("review: accumulate usage", "task", t.ID, "error", uErr)
		}
		if uErr := s.AppendTurnUsage(t.ID, store.TurnUsageRecord{
			Turn: t.Turns, Timestamp: time.Now().UTC(), SubAgent: store.SandboxActivityReview,
			InputTokens: usage.InputTokens, OutputTokens: usage.OutputTokens,
			CacheReadInputTokens: usage.CacheReadInputTokens, CacheCreationTokens: usage.CacheCreationTokens,
			CostUSD: usage.CostUSD,
		}); uErr != nil {
			logger.Handler.Warn("review: record when it was spent", "task", t.ID, "error", uErr)
		}
	}

	if result.Stopped != "" && result.Unresolved == 0 {
		reason, ok := reviewStopReasons[result.Stopped]
		if !ok {
			reason = reviewFailed
		}
		h.insertEventOrLog(ctx, t.ID, store.EventTypeSystem, map[string]string{
			"result": "Review: not finished. " + reason,
		})
		return h.storeUnfinishedReview(ctx, s, t.ID, reason, result.SessionDir)
	}
	if !stillWaiting(ctx, s, t.ID) {
		return nil
	}
	if err := s.UpdateTaskReview(ctx, t.ID, result.Unresolved, result.Headline, result.SessionDir); err != nil {
		return err
	}

	// Only a clean outcome lets autoimplement submit the task. With an open
	// attack the task stays in waiting until a person confirms the work or
	// resumes it, which clears the outcome and leads to a new review.
	if result.Unresolved == 0 {
		h.insertEventOrLog(ctx, t.ID, store.EventTypeSystem, map[string]string{
			"result": "Review: verification clean — no unresolved attacks.",
		})
	} else {
		h.insertEventOrLog(ctx, t.ID, store.EventTypeSystem, map[string]string{
			"result": fmt.Sprintf("Review: %d unresolved attack(s); task halted for review — confirm or resume with steering to re-verify.", result.Unresolved),
		})
	}
	return nil
}

const reviewFailed = "A reviewer could not be run or stopped with an error. The timeline of the task has the details."

// reviewStopReasons say to the person who reads the task why a review ended
// before the critics were done.
var reviewStopReasons = map[wadversarial.StopReason]string{
	wadversarial.StoppedByCostCap:   "The token limit for reviews was reached before the reviewers were done.",
	wadversarial.StoppedByBadOutput: "A reviewer did not answer in the expected form.",
	wadversarial.StoppedByInterrupt: "The review was interrupted.",
}

func (h *Handler) storeUnfinishedReview(ctx context.Context, s *store.Store, id uuid.UUID, reason, sessionDir string) error {
	if !stillWaiting(ctx, s, id) {
		return nil
	}
	return s.UpdateTaskReviewUnfinished(ctx, id, reason, sessionDir)
}

// stillWaiting reports whether the task has stayed in waiting during a review.
// Once it was resumed, submitted or removed the review speaks of work that has
// moved on, and its outcome is dropped.
func stillWaiting(ctx context.Context, s *store.Store, id uuid.UUID) bool {
	t, err := s.GetTask(ctx, id)
	return err == nil && t.Status == store.TaskStatusWaiting
}
