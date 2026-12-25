// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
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
// it started.
func (t *Task) enter(status TaskStatus) {
	t.Status = status
	if status == TaskStatusInProgress && t.StartedAt == nil {
		now := time.Now()
		t.StartedAt = &now
	}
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
	return s.mutateTask(id, func(t *Task) error {
		t.TitleGenerating = generating
		return nil
	})
}

// UpdateTaskTitle sets a task's display title.
func (s *Store) UpdateTaskTitle(_ context.Context, id uuid.UUID, title string) error {
	return s.mutateTask(id, func(t *Task) error {
		t.Title = title
		return nil
	})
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

// UpdateTaskTrace stores the JSON-marshaled topos trace graph produced by
// an agentic-flow run (see internal/agentgraph). The store keeps it as an opaque
// string so it never imports the topos package; the graph endpoint unmarshals it.
func (s *Store) UpdateTaskTrace(_ context.Context, id uuid.UUID, traceJSON string) error {
	return s.mutateTask(id, func(t *Task) error {
		t.Trace = &traceJSON
		return nil
	})
}

// UpdateTaskReview stores the verdict of a review that has judged the work.
// unresolved is the number of attacks that stand, headline the claim of the most
// disputed one, and sessionDir the .review/sessions/<id>/ folder of the run.
func (s *Store) UpdateTaskReview(_ context.Context, id uuid.UUID, unresolved int, headline, sessionDir string) error {
	return s.mutateTask(id, func(t *Task) error {
		t.clearReview()
		t.ReviewOutcome = reviewOutcomeOf(unresolved)
		t.ReviewUnresolved = &unresolved
		t.ReviewHeadline = headline
		t.ReviewSessionDir = sessionDir
		return nil
	})
}

// UpdateTaskReviewUnfinished stores that a review ended without a verdict, and
// why. sessionDir is empty when the run did not get as far as having one.
func (s *Store) UpdateTaskReviewUnfinished(_ context.Context, id uuid.UUID, reason, sessionDir string) error {
	return s.mutateTask(id, func(t *Task) error {
		t.clearReview()
		t.ReviewOutcome = ReviewUnfinished
		t.ReviewReason = reason
		t.ReviewSessionDir = sessionDir
		return nil
	})
}

func reviewOutcomeOf(unresolved int) ReviewOutcome {
	if unresolved == 0 {
		return ReviewClean
	}
	return ReviewAttacks
}

func (t *Task) clearReview() {
	t.ReviewOutcome = ""
	t.ReviewReason = ""
	t.ReviewUnresolved = nil
	t.ReviewHeadline = ""
	t.ReviewSessionDir = ""
}

// UpdateTaskCriteria sets a task's free-form acceptance Criteria. Callers gate
// this to backlog status (same constraint as editing the prompt); the store
// records it unconditionally.
func (s *Store) UpdateTaskCriteria(_ context.Context, id uuid.UUID, criteria string) error {
	return s.mutateTask(id, func(t *Task) error {
		t.Criteria = criteria
		return nil
	})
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
	return s.mutateTask(id, func(t *Task) error {
		t.Usage.Add(delta)
		if t.UsageBreakdown == nil {
			t.UsageBreakdown = make(map[SandboxActivity]TaskUsage)
		}
		prev := t.UsageBreakdown[agent]
		prev.Add(delta)
		t.UsageBreakdown[agent] = prev
		return nil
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

// UpdateTaskScheduledAt sets or clears the scheduled start time for a task.
// Pass nil to clear the schedule (task will be eligible for immediate promotion).
func (s *Store) UpdateTaskScheduledAt(_ context.Context, id uuid.UUID, scheduledAt *time.Time) error {
	return s.mutateTask(id, func(t *Task) error {
		if scheduledAt == nil {
			t.ScheduledAt = nil
		} else {
			ts := *scheduledAt
			t.ScheduledAt = &ts
		}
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

// AreDependenciesSatisfied reports whether every task listed in t.DependsOn has
// status TaskStatusDone. A missing or malformed dependency UUID is treated as
// unsatisfied to avoid silent unblocking.
func (s *Store) AreDependenciesSatisfied(_ context.Context, id uuid.UUID) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	t, ok := s.tasks[id]
	if !ok {
		return false, fmt.Errorf("task not found: %s", id)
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
		if dep.Status != TaskStatusDone {
			return false, nil
		}
	}
	return true, nil
}

// UpdateTaskBacklog edits prompt, timeout, fresh_start, mount_worktrees, and budget limits for backlog tasks.
func (s *Store) UpdateTaskBacklog(_ context.Context, id uuid.UUID, prompt *string, timeout *int, freshStart *bool, mountWorktrees *bool, sandboxByActivity *map[SandboxActivity]harness.ID, maxCostUSD *float64, maxInputTokens *int) error {
	return s.mutateTask(id, func(t *Task) error {
		if prompt != nil {
			t.Prompt = *prompt
		}
		if timeout != nil {
			t.Timeout = clampTimeout(*timeout)
		}
		if freshStart != nil {
			t.FreshStart = *freshStart
		}
		if mountWorktrees != nil {
			t.MountWorktrees = *mountWorktrees
		}
		if sandboxByActivity != nil {
			t.SandboxByActivity = normalizeSandboxByActivity(*sandboxByActivity)
		}
		if maxCostUSD != nil {
			v := *maxCostUSD
			if v < 0 {
				v = 0
			}
			t.MaxCostUSD = v
		}
		if maxInputTokens != nil {
			v := max(*maxInputTokens, 0)
			t.MaxInputTokens = v
		}
		return nil
	})
}

// UpdateTaskBudget updates the max_cost_usd and max_input_tokens guardrails on
// a task. Unlike UpdateTaskBacklog it is not gated on status, so it can be
// called for waiting tasks to "raise the limit" from the UI.
func (s *Store) UpdateTaskBudget(_ context.Context, id uuid.UUID, maxCostUSD *float64, maxInputTokens *int) error {
	return s.mutateTask(id, func(t *Task) error {
		if maxCostUSD != nil {
			v := *maxCostUSD
			if v < 0 {
				v = 0
			}
			t.MaxCostUSD = v
		}
		if maxInputTokens != nil {
			v := max(*maxInputTokens, 0)
			t.MaxInputTokens = v
		}
		return nil
	})
}

// UpdateTaskSandbox stores the task sandbox selection (e.g. "claude" or "codex").
func (s *Store) UpdateTaskSandbox(_ context.Context, id uuid.UUID, sb harness.ID) error {
	return s.mutateTask(id, func(t *Task) error {
		t.Sandbox = harness.NormalizeID(string(sb))
		return nil
	})
}

// UpdateTaskModelOverride replaces the task's per-task model pin;
// empty string clears it.
func (s *Store) UpdateTaskModelOverride(_ context.Context, id uuid.UUID, model string) error {
	return s.mutateTask(id, func(t *Task) error {
		t.ModelOverride = modelOverride(model)
		return nil
	})
}

// UpdateTaskCustomPatterns replaces the custom pass/fail regex pattern slices on a task.
// Passing a nil slice clears the corresponding field; passing a non-nil empty slice also clears it.
func (s *Store) UpdateTaskCustomPatterns(_ context.Context, id uuid.UUID, passPatterns, failPatterns []string) error {
	return s.mutateTask(id, func(t *Task) error {
		if len(passPatterns) == 0 {
			t.CustomPassPatterns = nil
		} else {
			t.CustomPassPatterns = append([]string(nil), passPatterns...)
		}
		if len(failPatterns) == 0 {
			t.CustomFailPatterns = nil
		} else {
			t.CustomFailPatterns = append([]string(nil), failPatterns...)
		}
		return nil
	})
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
	return s.mutateTask(id, func(t *Task) error {
		t.startOver(newPrompt, freshStart)
		t.AutoRetryCount = 0
		t.AutoRetryBudget = maps.Clone(defaultAutoRetryBudget)
		return nil
	})
}

// ErrNoAutoRetryLeft is returned by AutoRetryTask for a task that did not
// fail, or not with something a retry can help, or was retried often enough.
var ErrNoAutoRetryLeft = errors.New("no automatic retry left")

// AutoRetryTask puts a failed task back in the backlog without a person asking
// for it, and spends one of its automatic retries. Only ResetTaskForRetry
// grants new ones.
func (s *Store) AutoRetryTask(_ context.Context, id uuid.UUID) error {
	return s.mutateTask(id, func(t *Task) error {
		if t.Status != TaskStatusFailed || !IsAutoRetryEligible(*t, t.FailureCategory) {
			return ErrNoAutoRetryLeft
		}
		t.AutoRetryCount++
		t.AutoRetryBudget[t.FailureCategory]--
		t.startOver(t.Prompt, false)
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
	t.ExecutionAttempt = t.CurrentAttempt() + 1
	t.RetryHistory = append(t.RetryHistory, record)
	t.PromptHistory = append(t.PromptHistory, t.Prompt)

	t.Status = TaskStatusBacklog
	t.Prompt = newPrompt
	t.FreshStart = freshStart
	t.FailureCategory = ""
	t.Result = nil
	t.StopReason = nil
	t.Turns = 0
	t.CommitHashes = nil
	t.BaseCommitHashes = nil
	t.IsTestRun = false
	t.LastTestResult = ""
	t.PendingTestFeedback = ""
	t.TestFailCount = 0
	t.CurrentRefinement = nil
	if freshStart {
		t.WorktreePaths = nil
		t.BranchName = ""
		t.RefineSessions = nil
	}
}

// SetTaskArchived sets the archived flag on a task.
func (s *Store) SetTaskArchived(_ context.Context, id uuid.UUID, archived bool) error {
	return s.mutateTask(id, func(t *Task) error {
		t.Archived = archived
		return nil
	})
}

// ResumeTask puts a task back to work from any status, with a new timeout when
// one is given.
func (s *Store) ResumeTask(_ context.Context, id uuid.UUID, timeout *int) error {
	return s.mutateTask(id, func(t *Task) error {
		t.enter(TaskStatusInProgress)
		if timeout != nil {
			t.Timeout = clampTimeout(*timeout)
		}
		return nil
	})
}

// UpdateRoutineSchedule sets the routine's fixed-interval schedule. A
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
		t.RoutineEnabled = enabled
		if !enabled {
			t.RoutineNextRun = nil
		}
		return nil
	})
}

// RoutineEdit is a change to what a routine tells the tasks it makes. A nil
// field stays as it is.
type RoutineEdit struct {
	Title              *string
	Prompt             *string
	Criteria           *string
	Timeout            *int
	Model              *string
	Sandbox            *harness.ID
	SandboxByActivity  *map[SandboxActivity]harness.ID
	MaxCostUSD         *float64
	MaxInputTokens     *int
	CustomPassPatterns []string
	CustomFailPatterns []string
}

// EditRoutine makes all the changes of e or, when they cannot be saved, none.
func (s *Store) EditRoutine(_ context.Context, id uuid.UUID, e RoutineEdit) error {
	return s.mutateTask(id, func(t *Task) error {
		if !t.IsRoutine() {
			return fmt.Errorf("task %s is not a routine", id)
		}
		set(&t.Title, e.Title)
		set(&t.Prompt, e.Prompt)
		set(&t.Criteria, e.Criteria)
		set(&t.MaxCostUSD, e.MaxCostUSD)
		set(&t.MaxInputTokens, e.MaxInputTokens)
		if e.Timeout != nil {
			t.Timeout = clampTimeout(*e.Timeout)
		}
		if e.Model != nil {
			t.ModelOverride = modelOverride(*e.Model)
		}
		if e.Sandbox != nil {
			t.Sandbox = harness.NormalizeID(string(*e.Sandbox))
		}
		if e.SandboxByActivity != nil {
			t.SandboxByActivity = normalizeSandboxByActivity(*e.SandboxByActivity)
		}
		if e.CustomPassPatterns != nil {
			t.CustomPassPatterns = slices.Clone(e.CustomPassPatterns)
		}
		if e.CustomFailPatterns != nil {
			t.CustomFailPatterns = slices.Clone(e.CustomFailPatterns)
		}
		return nil
	})
}

func set[T any](field, to *T) {
	if to != nil {
		*field = *to
	}
}

// modelOverride is the stored form of a model that was asked for; nil means
// the default.
func modelOverride(model string) *string {
	if model = strings.TrimSpace(model); model == "" {
		return nil
	}
	return &model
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
// Unlike UpdateTaskBacklog it is not restricted to backlog status.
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
