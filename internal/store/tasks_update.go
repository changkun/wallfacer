// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/evidence"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/schedule"
)

// UpdateTaskStatus moves a task to status, or returns
// statemachine.ErrInvalidTransition when the task may not go there.
func (s *Store) UpdateTaskStatus(_ context.Context, id uuid.UUID, status TaskStatus) error {
	return s.setStatus(id, func(t *Task) error {
		if err := TaskMachine.Validate(t.Status, status); err != nil {
			return err
		}
		t.enter(status)
		return nil
	})
}

// ForceUpdateTaskStatus moves a task to status from any other. It is for
// recovery, which must succeed whatever the state, and for test fixtures.
func (s *Store) ForceUpdateTaskStatus(_ context.Context, id uuid.UUID, status TaskStatus) error {
	return s.setStatus(id, func(t *Task) error {
		t.enter(status)
		return nil
	})
}

// enter sets the status and, when the task runs for the first time, the time
// it started. A task that runs again has left behind why it stopped, unless its
// limit is still reached. The date of a task is used up when the task starts, so that
// one that is put back into the backlog does not start again.
func (t *Task) enter(status TaskStatus) {
	if t.Status == TaskStatusDone && status == TaskStatusInProgress {
		t.beginAgain()
	}
	t.Status = status
	t.QueuedAt = nil
	t.followLanding()
	if status != TaskStatusWaiting && status != TaskStatusInProgress { // work can be put on another commit meanwhile
		t.HeldHooks = nil
	}
	if status == TaskStatusInProgress {
		t.ScheduledAt = nil
		t.FailureCategory = ""
	}
	switch status {
	case TaskStatusCommitting, TaskStatusDone, TaskStatusFailed, TaskStatusCancelled:
		t.Asked = nil // nobody waits for the answers any more
	}
	if status == TaskStatusDone {
		t.keepMerge(time.Now())
	}
	if status == TaskStatusInProgress && t.StartedAt == nil {
		now := time.Now()
		t.StartedAt = &now
	}
}

// SetQueued puts a task of the backlog behind the ones that people have started before it, or
// takes it out of their queue, see [Task.QueuedAt].
func (s *Store) SetQueued(_ context.Context, id uuid.UUID, queued bool) error {
	return s.mutateTask(id, func(t *Task) error {
		if t.Status != TaskStatusBacklog {
			return ErrEditTask
		}
		if t.QueuedAt = nil; queued {
			t.QueuedAt = new(time.Now())
		}
		return nil
	})
}

// setStatus applies a change of status and what follows from it: the summary
// of a finished task, which is on disk before a subscriber hears of the
// change, and the compaction of an ended task's events.
func (s *Store) setStatus(id uuid.UUID, fn func(t *Task) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	t, err := s.applyLocked(id, fn)
	if err != nil {
		return err
	}
	if t.Status == TaskStatusDone {
		s.buildAndSaveSummary(*t)
		if s.OnDone != nil {
			go s.OnDone(deepCloneTask(t))
		}
	}
	s.notify(t, false)
	if isTerminalStatus(t.Status) {
		s.scheduleTerminalCompaction(id)
	}
	return nil
}

// scheduleTerminalCompaction compacts the task's event trace files in the
// background after a terminal-state transition. It captures the highest
// sequence number from in-memory state while the caller still holds s.mu, so
// the goroutine only compacts events that belong to the session that just
// finished — an immediate retry would otherwise bundle new-session events into
// the previous session's compact file. The caller must hold s.mu.
func (s *Store) scheduleTerminalCompaction(id uuid.UUID) {
	// Don't start new background work once Close has published the closed
	// flag: WaitCompaction may already be draining, and a late Add(1) would
	// race the Wait. Close publishes closed under s.mu and this runs under
	// s.mu, so the check and the publish are serialized. Skipping compaction
	// at shutdown only leaves trace events uncompacted; they load fine.
	if s.closed.Load() {
		return
	}
	maxSeq := int64(s.nextSeq[id] - 1)
	s.compactWg.Add(1)
	go func(taskID uuid.UUID, maxSeq int64) {
		defer s.compactWg.Done()
		if err := s.compactTaskEvents(taskID, maxSeq); err != nil {
			logger.Store.Error("failed to compact task traces", "task", taskID, "error", err)
		}
	}(id, maxSeq)
}

// buildAndSaveSummary constructs a TaskSummary from the in-memory task and
// persists it to data/<uuid>/summary.json atomically. It is called while
// s.mu is held for writing so the file is present before any subscriber is
// notified of the done transition. GetOversight reads directly from disk and
// does not acquire s.mu, so it is safe to call here.
func (s *Store) buildAndSaveSummary(task Task) {
	oversight, oversightErr := s.GetOversight(task.ID)
	if oversightErr != nil {
		logger.Store.Warn("buildAndSaveSummary: GetOversight failed", "task", task.ID, "error", oversightErr)
	}
	phaseCount := 0
	if oversight != nil {
		phaseCount = len(oversight.Phases)
	}

	duration := task.UpdatedAt.Sub(task.CreatedAt).Seconds()
	execDuration := duration // fallback: same as wall-clock if no StartedAt
	if task.StartedAt != nil {
		execDuration = task.UpdatedAt.Sub(*task.StartedAt).Seconds()
	}

	summary := TaskSummary{
		TaskID:                   task.ID,
		Title:                    task.Title,
		Status:                   task.Status,
		CompletedAt:              task.UpdatedAt,
		CreatedAt:                task.CreatedAt,
		DurationSeconds:          duration,
		ExecutionDurationSeconds: execDuration,
		TotalTurns:               task.Turns,
		TotalCostUSD:             task.Usage.CostUSD,
		ByActivity:               task.UsageBreakdown,
		TestResult:               task.LastTestResult,
		PhaseCount:               phaseCount,
		FailureCategory:          task.FailureCategory,
	}

	if err := s.SaveSummary(task.ID, summary); err != nil {
		logger.Store.Warn("failed to save task summary", "task", task.ID, "error", err)
	}
}

// UpdateTaskTitleGenerating publishes whether a title agent is running.
func (s *Store) UpdateTaskTitleGenerating(_ context.Context, id uuid.UUID, generating bool) error {
	return s.annotate(id, func(t *Task) { t.TitleGenerating = generating })
}

// UpdateTaskTitle sets a task's display title.
func (s *Store) UpdateTaskTitle(_ context.Context, id uuid.UUID, title string) error {
	return s.annotate(id, func(t *Task) { t.Title = title })
}

// LeaveUndescribed notes that nobody could write what the task lacks, see [Task.Undescribed].
func (s *Store) LeaveUndescribed(_ context.Context, id uuid.UUID) error {
	return s.annotate(id, func(t *Task) { t.Undescribed = true })
}

// UpdateTaskTurns updates only the turn counter for a task, leaving all other
// fields (Result, SessionID, StopReason) unchanged. Used during test runs so
// that the implementation agent's output is not overwritten.
func (s *Store) UpdateTaskTurns(_ context.Context, id uuid.UUID, turns int) error {
	return s.mutateTask(id, func(t *Task) error {
		t.Turns = turns
		return nil
	})
}

// UpdateTaskResult stores the final output, session ID, stop reason, and turn count.
func (s *Store) UpdateTaskResult(_ context.Context, id uuid.UUID, result, sessionID, stopReason string, turns int) error {
	return s.mutateTask(id, func(t *Task) error {
		t.Result = &result
		t.SessionID = &sessionID
		t.StopReason = &stopReason
		t.Turns = turns
		return nil
	})
}

// UpdateTaskSession stores the session and the turns of a task whose agent did
// not come to an answer. The last answer stays.
func (s *Store) UpdateTaskSession(_ context.Context, id uuid.UUID, sessionID string, turns int) error {
	return s.mutateTask(id, func(t *Task) error {
		t.SessionID = &sessionID
		t.Turns = turns
		return nil
	})
}

// ErrWorkMovedOn refuses the outcome of a review for a task that does not wait with the work
// that was reviewed.
var ErrWorkMovedOn = errors.New("the task does not wait with the work that was reviewed")

// UpdateTaskReview stores the verdict of a review that has judged the work.
// of is the task as it was when the review began, unresolved the number of attacks that
// stand, headline the claim of the most disputed one, and sessionDir the
// .review/sessions/<id>/ folder of the run.
func (s *Store) UpdateTaskReview(_ context.Context, of *Task, unresolved int, headline, sessionDir string) error {
	return s.endReview(of, func(t *Task) {
		t.ReviewOutcome = reviewOutcomeOf(unresolved)
		t.ReviewUnresolved = &unresolved
		t.ReviewHeadline = headline
		t.ReviewSessionDir = sessionDir
	})
}

// UpdateTaskReviewUnfinished stores that a review ended without a verdict, and
// why. of is the task as it was when the review began. sessionDir is empty when the run did
// not get as far as having one.
func (s *Store) UpdateTaskReviewUnfinished(_ context.Context, of *Task, reason, sessionDir string) error {
	return s.endReview(of, func(t *Task) {
		t.ReviewOutcome = ReviewUnfinished
		t.ReviewReason = reason
		t.ReviewSessionDir = sessionDir
	})
}

// endReview stores what a review came to in place of what an earlier one did, or returns
// ErrWorkMovedOn. A review takes minutes, in which the agent may have changed the work and
// wait again.
func (s *Store) endReview(of *Task, set func(*Task)) error {
	return s.mutateTask(of.ID, func(t *Task) error {
		if t.Status != TaskStatusWaiting || t.work != of.work {
			return ErrWorkMovedOn
		}
		t.forgetReview()
		set(t)
		return nil
	})
}

func reviewOutcomeOf(unresolved int) ReviewOutcome {
	if unresolved == 0 {
		return ReviewClean
	}
	return ReviewAttacks
}

// clearReview forgets what a review came to because its work is no longer the work of the
// task. What a review that runs now comes to does not count either.
func (t *Task) clearReview() {
	t.work++
	t.forgetReview()
}

func (t *Task) forgetReview() {
	t.ReviewOutcome = ""
	t.ReviewReason = ""
	t.ReviewUnresolved = nil
	t.ReviewHeadline = ""
	t.ReviewSessionDir = ""
}

// ClearReviewResult removes the outcome of a task's review, so that the task is
// reviewed again. A review judges the work as it was, and says nothing about it
// once a resumed task has changed it.
func (s *Store) ClearReviewResult(_ context.Context, id uuid.UUID) error {
	return s.mutateTask(id, func(t *Task) error {
		t.clearReview()
		return nil
	})
}

// AccumulateSubAgentUsage adds token/cost deltas to the task's running totals
// and records the contribution under the named sub-agent in UsageBreakdown.
// agent should be one of the SandboxActivity constants.
func (s *Store) AccumulateSubAgentUsage(_ context.Context, id uuid.UUID, agent SandboxActivity, delta TaskUsage) error {
	return s.annotate(id, func(t *Task) {
		t.Usage.Add(delta)
		if t.UsageBreakdown == nil {
			t.UsageBreakdown = make(map[SandboxActivity]TaskUsage)
		}
		prev := t.UsageBreakdown[agent]
		prev.Add(delta)
		t.UsageBreakdown[agent] = prev
	})
}

// Why MoveTask refuses.
var (
	ErrMoveTask  = errors.New("the task to move is not in the backlog")
	ErrMoveAfter = errors.New("the task to move after is not another one in the backlog")
)

// MoveTask puts a backlog task right after another one, or first when after is
// nil. The backlog is numbered anew from the top, so that no two tasks share a
// place; when one of the new places cannot be saved, all stay where they were.
func (s *Store) MoveTask(_ context.Context, id uuid.UUID, after *uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	var backlog []Task
	for taskID := range s.tasksByStatus[TaskStatusBacklog] {
		if t := s.tasks[taskID]; t != nil && !t.Archived {
			backlog = append(backlog, deepCloneTask(t))
		}
	}
	slices.SortFunc(backlog, cmpTaskPositionCreatedAt)
	from := slices.IndexFunc(backlog, func(t Task) bool { return t.ID == id })
	if from < 0 {
		return ErrMoveTask
	}
	moved := backlog[from]
	backlog = slices.Delete(backlog, from, from+1)
	to := 0
	if after != nil {
		to = 1 + slices.IndexFunc(backlog, func(t Task) bool { return t.ID == *after })
		if to == 0 {
			return ErrMoveAfter
		}
	}
	backlog = slices.Insert(backlog, to, moved)

	now := time.Now()
	var changed []*Task
	for i := range backlog {
		t := &backlog[i]
		if t.Position == i {
			continue
		}
		t.Position, t.UpdatedAt = i, now
		if err := s.saveTask(t); err != nil {
			for _, saved := range changed {
				if undoErr := s.saveTask(s.tasks[saved.ID]); undoErr != nil {
					logger.Store.Error("put a task back to its place", "task", saved.ID, "error", undoErr)
				}
			}
			return err
		}
		changed = append(changed, t)
	}
	for _, t := range changed {
		s.tasks[t.ID] = t
		s.notify(t, false)
	}
	return nil
}

// UpdateTaskPosition updates the task board column sort position.
func (s *Store) UpdateTaskPosition(_ context.Context, id uuid.UUID, position int) error {
	return s.mutateTask(id, func(t *Task) error {
		t.Position = position
		return nil
	})
}

// UpdateTaskDependsOn sets the list of task UUID strings that must all reach
// TaskStatusDone before this task is auto-promoted. An empty or nil slice clears
// all dependencies.
func (s *Store) UpdateTaskDependsOn(_ context.Context, id uuid.UUID, dependsOn []string) error {
	return s.mutateTask(id, func(t *Task) error {
		if len(dependsOn) == 0 {
			t.DependsOn = nil // normalize so omitempty keeps JSON clean
		} else {
			t.DependsOn = dependsOn
		}
		return nil
	})
}

// UpdateTaskTags sets the tag labels for a task. An empty or nil slice clears
// all tags.
func (s *Store) UpdateTaskTags(_ context.Context, id uuid.UUID, tags []string) error {
	return s.mutateTask(id, func(t *Task) error {
		if len(tags) == 0 {
			t.Tags = nil
		} else {
			t.Tags = append([]string(nil), tags...)
		}
		return nil
	})
}

// AreDependenciesSatisfied reports whether the work of every task listed in
// t.DependsOn has landed, also when that task goes on with more. A missing or malformed dependency UUID is treated as
// unsatisfied to avoid silent unblocking.
func (s *Store) AreDependenciesSatisfied(_ context.Context, id uuid.UUID) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	t, ok := s.tasks[id]
	if !ok {
		return false, fmt.Errorf("%w: %s", ErrTaskNotFound, id)
	}
	for _, depStr := range t.DependsOn {
		depID, err := uuid.Parse(depStr)
		if err != nil {
			return false, nil // malformed UUID → unsatisfied
		}
		dep, ok := s.tasks[depID]
		if !ok {
			// Dependency was deleted or purged. Treat as unsatisfied to
			// prevent silent unblocking. In normal operation, DeleteTask
			// cleans up orphaned dependency references, so this path only
			// fires for race conditions or data corruption.
			return false, nil
		}
		if !dep.HasLanded() {
			return false, nil
		}
	}
	return true, nil
}

// UpdateTaskEnvironment records the execution environment captured at the start of Run().
// The environment is written atomically alongside the task and broadcast to SSE subscribers.
func (s *Store) UpdateTaskEnvironment(_ context.Context, id uuid.UUID, env ExecutionEnvironment) error {
	return s.mutateTask(id, func(t *Task) error {
		t.Environment = &env
		return nil
	})
}

// ResetTaskForRetry puts a task that ended back in the backlog because a person
// asked for it, and grants it a new round of automatic retries. freshStart
// makes the next run begin without the session and the worktree of the last.
func (s *Store) ResetTaskForRetry(_ context.Context, id uuid.UUID, newPrompt string, freshStart bool) error {
	err := s.startOver(id, func(t *Task) error {
		t.startOver(newPrompt, freshStart)
		t.AutoRetryCount = 0
		t.AutoRetryBudget = maps.Clone(defaultAutoRetryBudget)
		return nil
	})
	if err == nil && freshStart { // it is about files that are given up
		s.dropEvidence(id, func(string) bool { return false })
	}
	return err
}

// startOver changes a task that begins again. The turns count from 1 again, so the output of the
// ones that are given up goes: it would stand among that of the next run. That of the hooks
// goes with the work that they ran on.
func (s *Store) startOver(id uuid.UUID, fn func(t *Task) error) error {
	if err := s.mutateTask(id, fn); err != nil {
		return err
	}
	turns, err := s.backend.ListBlobs(id, turnPrefix)
	ofHooks, listErr := s.backend.ListBlobs(id, hookPrefix)
	err = errors.Join(err, listErr)
	for _, key := range slices.Concat(turns, ofHooks) {
		err = errors.Join(err, s.backend.DeleteBlob(id, key))
	}
	if err != nil {
		// The task begins again nevertheless, and only its record says too much.
		logger.Store.Warn("the output of an earlier run is still there", "task", id, "error", err)
	}
	return nil
}

// ErrNoAutoRetryLeft is returned by AutoRetryTask for a task that did not
// fail, or not with something a retry can help, or was retried often enough.
var ErrNoAutoRetryLeft = errors.New("no automatic retry left")

// AutoRetryTask puts a failed task back in the backlog without a person asking
// for it, and spends one of its automatic retries. Only ResetTaskForRetry
// grants new ones. The task gets this moment as its date, so that it starts whether or
// not the workspace starts tasks by itself: somebody has started this one already.
func (s *Store) AutoRetryTask(_ context.Context, id uuid.UUID) error {
	return s.startOver(id, func(t *Task) error {
		if t.Status != TaskStatusFailed || !IsAutoRetryEligible(*t, t.FailureCategory) {
			return ErrNoAutoRetryLeft
		}
		t.AutoRetryCount++
		t.AutoRetryBudget[t.FailureCategory]--
		t.startOver(t.Prompt, false)
		t.ScheduledAt = new(time.Now())
		return nil
	})
}

// startOver records the run that ended and clears what it left on the task.
func (t *Task) startOver(newPrompt string, freshStart bool) {
	record := RetryRecord{
		RetiredAt:       time.Now(),
		Prompt:          t.Prompt,
		Status:          t.Status,
		Turns:           t.Turns,
		CostUSD:         t.Usage.CostUSD,
		FailureCategory: t.FailureCategory,
	}
	if t.Result != nil {
		record.Result = sanitize.Truncate(*t.Result, 2000)
	}
	if t.SessionID != nil {
		record.SessionID = *t.SessionID
	}
	t.ExecutionAttempt++
	t.RetryHistory = append(t.RetryHistory, record)
	t.PromptHistory = append(t.PromptHistory, t.Prompt)

	t.enter(TaskStatusBacklog)
	t.Prompt = newPrompt
	t.FreshStart = freshStart
	t.FailureCategory = ""
	t.Result = nil
	t.StopReason = nil
	t.Steps, t.Hooks = nil, nil
	t.Turns = 0
	t.CommitHashes = nil
	t.BaseCommitHashes = nil
	t.dropTest()
	// What people said is still to be read; the rest was about the work that is
	// given up.
	t.Inbox = slices.DeleteFunc(t.Inbox, func(m Message) bool { return !m.waits() || m.From.Kind == FromWallfacer })
	t.Asked = nil
	t.TestFailCount, t.HookRounds, t.Alone = 0, 0, 0
	t.clearReview()
	if freshStart {
		t.Evidence, t.Unchanged = evidence.Count{}, false
		t.Conversations = nil
		t.WorktreePaths = nil
		t.BranchName = ""
		t.Targets = nil
		t.Pulls = nil
	}
}

// SetTaskArchived sets the archived flag on a task.
func (s *Store) SetTaskArchived(_ context.Context, id uuid.UUID, archived bool) error {
	return s.mutateTask(id, func(t *Task) error {
		t.Archived = archived
		return nil
	})
}

// UpdateRoutineSchedule sets the routine's fixed-interval schedule in place of the
// time of day that it may have. A
// non-positive intervalSeconds pauses the routine without altering its
// enabled flag. Returns an error if the task is not a routine card.
func (s *Store) UpdateRoutineSchedule(_ context.Context, id uuid.UUID, intervalSeconds int) error {
	return s.mutateTask(id, func(t *Task) error {
		if !t.IsRoutine() {
			return fmt.Errorf("task %s is not a routine", id)
		}
		if intervalSeconds < 0 {
			intervalSeconds = 0
		}
		t.RoutineIntervalSeconds = intervalSeconds
		t.RoutineDaily, t.RoutineSetAt = nil, nil
		return nil
	})
}

// UpdateRoutineDaily has the routine run at a time of day in place of the interval
// that it may have.
func (s *Store) UpdateRoutineDaily(_ context.Context, id uuid.UUID, daily schedule.Daily) error {
	return s.mutateTask(id, func(t *Task) error {
		if !t.IsRoutine() {
			return fmt.Errorf("task %s is not a routine", id)
		}
		t.RoutineDaily, t.RoutineSetAt = &daily, new(time.Now())
		t.RoutineIntervalSeconds = 0
		return nil
	})
}

// UpdateRoutineEnabled toggles whether the scheduler engine should arm a
// timer for this routine. Disabling clears RoutineNextRun so the UI does
// not show a stale countdown.
func (s *Store) UpdateRoutineEnabled(_ context.Context, id uuid.UUID, enabled bool) error {
	return s.mutateTask(id, func(t *Task) error {
		if !t.IsRoutine() {
			return fmt.Errorf("task %s is not a routine", id)
		}
		if enabled && !t.RoutineEnabled && t.RoutineDaily != nil {
			t.RoutineSetAt = new(time.Now())
		}
		t.RoutineEnabled = enabled
		if !enabled {
			t.RoutineNextRun = nil
		}
		return nil
	})
}

// EditRoutine makes all the changes of e or, when they cannot be saved, none.
func (s *Store) EditRoutine(ctx context.Context, id uuid.UUID, e TaskEdit) error {
	return s.edit(ctx, id, e, func(t *Task) error {
		if !t.IsRoutine() {
			return fmt.Errorf("task %s is not a routine", id)
		}
		return nil
	})
}

// UpdateRoutineNextRun records the engine's computed next-fire time. nil
// clears the field (used when disabling or between stop and re-arm).
func (s *Store) UpdateRoutineNextRun(_ context.Context, id uuid.UUID, next *time.Time) error {
	return s.mutateTask(id, func(t *Task) error {
		if !t.IsRoutine() {
			return fmt.Errorf("task %s is not a routine", id)
		}
		if next == nil || next.IsZero() {
			t.RoutineNextRun = nil
			return nil
		}
		ts := *next
		t.RoutineNextRun = &ts
		return nil
	})
}

// UpdateRoutineLastFiredAt records the timestamp of the most recent fire
// (successful or failed) so the UI can display "fired Nm ago".
func (s *Store) UpdateRoutineLastFiredAt(_ context.Context, id uuid.UUID, fired *time.Time) error {
	return s.mutateTask(id, func(t *Task) error {
		if !t.IsRoutine() {
			return fmt.Errorf("task %s is not a routine", id)
		}
		if fired == nil || fired.IsZero() {
			t.RoutineLastFiredAt = nil
			return nil
		}
		ts := *fired
		t.RoutineLastFiredAt = &ts
		return nil
	})
}

// UpdateTaskPromptDirect sets the prompt on a backlog or waiting task.
// Returns the previous prompt and whether the task is in waiting state (resume_hint).
// Unlike EditTask it is not restricted to backlog status.
func (s *Store) UpdateTaskPromptDirect(_ context.Context, id uuid.UUID, newPrompt string) (prevPrompt string, resumeHint bool, err error) {
	err = s.mutateTask(id, func(t *Task) error {
		if t.Status != TaskStatusBacklog && t.Status != TaskStatusWaiting {
			return fmt.Errorf("task status %q does not allow prompt updates; must be backlog or waiting", t.Status)
		}
		prevPrompt = t.Prompt
		resumeHint = t.Status == TaskStatusWaiting
		t.Prompt = newPrompt
		return nil
	})
	return
}
