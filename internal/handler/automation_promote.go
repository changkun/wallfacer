// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/watcher"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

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

// autoPromoteCandidate holds a task eligible for auto-promotion and whether it
// is a resume (waiting task with failed-test feedback) vs a fresh backlog promote.
// Populated by Phase 1 and consumed by Phase 2 of the two-phase protocol.
type autoPromoteCandidate struct {
	task     store.Task
	store    *store.Store // the store that owns this task
	isResume bool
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
						h.recordOnce(ctx, s, t.ID, fmt.Sprintf(
							"The test failed %d times in a row, so automation does not go on. Reply to the agent to continue.", t.TestFailCount))
						continue
					}
					candidates = append(candidates, autoPromoteCandidate{
						task:     *t,
						store:    s,
						isResume: true,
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
						continue
					}

					logger.Handler.Info("auto-promote: resuming waiting task from failed test feedback",
						"task", freshTask.ID)
					if err := h.resumeWaitingTaskWithFeedbackLocked(ctx, freshTask, freshTask.PendingTestFeedback, store.TriggerFeedback, "The reply came from automation, because the test failed."); err != nil {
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

				// While agents cannot be started, every promotion would fail at once
				// and make room for the next. The first agent after a pause is a
				// trial, and no other starts next to it.
				trial := h.runner.LaunchBreakerOpen()
				if !h.runner.LaunchBreakerAllow() {
					logger.Handler.Warn("auto-promote skipped: agents cannot be started")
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
				if trial {
					break
				}
			}

			return promoted, nil
		},
	})
}
