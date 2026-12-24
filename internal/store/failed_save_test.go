// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store_test

import (
	"context"
	"errors"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

var errDiskFull = errors.New("disk full")

// fullDisk is a filesystem backend whose task writes fail once full is set.
type fullDisk struct {
	*store.FilesystemBackend
	full atomic.Bool
}

func (b *fullDisk) SaveTask(t *store.Task) error {
	if b.full.Load() {
		return errDiskFull
	}
	return b.FilesystemBackend.SaveTask(t)
}

// TestFailedSaveLeavesTheTaskAsItWas checks every update of a task: when the
// change cannot be written, a reader sees the task, its column and its search
// text as before, and nobody is told about a change.
func TestFailedSaveLeavesTheTaskAsItWas(t *testing.T) {
	ctx := context.Background()
	text, number, yes, cost := "changed", 7, true, 1.5
	soon := time.Now().Add(time.Hour)

	updates := []struct {
		name    string
		status  store.TaskStatus // of the task before the update
		routine bool
		update  func(*store.Store, uuid.UUID) error
	}{
		{name: "UpdateTaskStatus", update: func(s *store.Store, id uuid.UUID) error {
			return s.UpdateTaskStatus(ctx, id, store.TaskStatusInProgress)
		}},
		{name: "ForceUpdateTaskStatus", update: func(s *store.Store, id uuid.UUID) error {
			return s.ForceUpdateTaskStatus(ctx, id, store.TaskStatusDone)
		}},
		{name: "CancelTask", status: store.TaskStatusWaiting, update: func(s *store.Store, id uuid.UUID) error {
			return s.CancelTask(ctx, id)
		}},
		{name: "ResumeTask", status: store.TaskStatusFailed, update: func(s *store.Store, id uuid.UUID) error {
			return s.ResumeTask(ctx, id, &number)
		}},
		{name: "ResetTaskForRetry", status: store.TaskStatusFailed, update: func(s *store.Store, id uuid.UUID) error {
			return s.ResetTaskForRetry(ctx, id, text, true)
		}},
		{name: "ArchiveAllDone", status: store.TaskStatusDone, update: func(s *store.Store, _ uuid.UUID) error {
			_, err := s.ArchiveAllDone(ctx)
			return err
		}},
		{name: "SetTaskArchived", status: store.TaskStatusDone, update: func(s *store.Store, id uuid.UUID) error {
			return s.SetTaskArchived(ctx, id, true)
		}},
		{name: "UpdateTaskTitle", update: func(s *store.Store, id uuid.UUID) error {
			return s.UpdateTaskTitle(ctx, id, text)
		}},
		{name: "UpdateTaskTitleGenerating", update: func(s *store.Store, id uuid.UUID) error {
			return s.UpdateTaskTitleGenerating(ctx, id, true)
		}},
		{name: "UpdateTaskTurns", update: func(s *store.Store, id uuid.UUID) error {
			return s.UpdateTaskTurns(ctx, id, number)
		}},
		{name: "UpdateTaskResult", update: func(s *store.Store, id uuid.UUID) error {
			return s.UpdateTaskResult(ctx, id, text, text, text, number)
		}},
		{name: "UpdateTaskTrace", update: func(s *store.Store, id uuid.UUID) error {
			return s.UpdateTaskTrace(ctx, id, text)
		}},
		{name: "UpdateTaskReview", update: func(s *store.Store, id uuid.UUID) error {
			return s.UpdateTaskReview(ctx, id, number, text, text)
		}},
		{name: "UpdateTaskReviewUnfinished", update: func(s *store.Store, id uuid.UUID) error {
			return s.UpdateTaskReviewUnfinished(ctx, id, text, text)
		}},
		{name: "ClearReviewResult", update: func(s *store.Store, id uuid.UUID) error {
			return s.ClearReviewResult(ctx, id)
		}},
		{name: "UpdateTaskCriteria", update: func(s *store.Store, id uuid.UUID) error {
			return s.UpdateTaskCriteria(ctx, id, text)
		}},
		{name: "AccumulateSubAgentUsage", update: func(s *store.Store, id uuid.UUID) error {
			return s.AccumulateSubAgentUsage(ctx, id, store.SandboxActivityTest, store.TaskUsage{CostUSD: cost})
		}},
		{name: "UpdateTaskPosition", update: func(s *store.Store, id uuid.UUID) error {
			return s.UpdateTaskPosition(ctx, id, number)
		}},
		{name: "UpdateTaskScheduledAt", update: func(s *store.Store, id uuid.UUID) error {
			return s.UpdateTaskScheduledAt(ctx, id, &soon)
		}},
		{name: "UpdateTaskDependsOn", update: func(s *store.Store, id uuid.UUID) error {
			return s.UpdateTaskDependsOn(ctx, id, []string{uuid.NewString()})
		}},
		{name: "UpdateTaskTags", update: func(s *store.Store, id uuid.UUID) error {
			return s.UpdateTaskTags(ctx, id, []string{text})
		}},
		{name: "UpdateTaskBacklog", update: func(s *store.Store, id uuid.UUID) error {
			routes := map[store.SandboxActivity]harness.ID{store.SandboxActivityTesting: harness.Codex}
			return s.UpdateTaskBacklog(ctx, id, &text, &number, &yes, &yes, &routes, &cost, &number)
		}},
		{name: "UpdateTaskBudget", update: func(s *store.Store, id uuid.UUID) error {
			return s.UpdateTaskBudget(ctx, id, &cost, &number)
		}},
		{name: "UpdateTaskSandbox", update: func(s *store.Store, id uuid.UUID) error {
			return s.UpdateTaskSandbox(ctx, id, harness.Codex)
		}},
		{name: "UpdateTaskModelOverride", update: func(s *store.Store, id uuid.UUID) error {
			return s.UpdateTaskModelOverride(ctx, id, text)
		}},
		{name: "UpdateTaskCustomPatterns", update: func(s *store.Store, id uuid.UUID) error {
			return s.UpdateTaskCustomPatterns(ctx, id, []string{text}, []string{text})
		}},
		{name: "UpdateTaskEnvironment", update: func(s *store.Store, id uuid.UUID) error {
			return s.UpdateTaskEnvironment(ctx, id, store.ExecutionEnvironment{ModelName: text})
		}},
		{name: "UpdateTaskPromptDirect", update: func(s *store.Store, id uuid.UUID) error {
			_, _, err := s.UpdateTaskPromptDirect(ctx, id, text)
			return err
		}},
		{name: "EditRoutine", routine: true, update: func(s *store.Store, id uuid.UUID) error {
			return s.EditRoutine(ctx, id, store.RoutineEdit{Title: &text, Prompt: &text, MaxCostUSD: &cost})
		}},
		{name: "UpdateRoutineSchedule", routine: true, update: func(s *store.Store, id uuid.UUID) error {
			return s.UpdateRoutineSchedule(ctx, id, number)
		}},
		{name: "UpdateRoutineEnabled", routine: true, update: func(s *store.Store, id uuid.UUID) error {
			return s.UpdateRoutineEnabled(ctx, id, true)
		}},
		{name: "UpdateRoutineNextRun", routine: true, update: func(s *store.Store, id uuid.UUID) error {
			return s.UpdateRoutineNextRun(ctx, id, &soon)
		}},
		{name: "UpdateRoutineLastFiredAt", routine: true, update: func(s *store.Store, id uuid.UUID) error {
			return s.UpdateRoutineLastFiredAt(ctx, id, &soon)
		}},
		{name: "UpdateTaskWorktrees", update: func(s *store.Store, id uuid.UUID) error {
			return s.UpdateTaskWorktrees(ctx, id, map[string]string{"/repo": "/tree"}, text)
		}},
		{name: "UpdateTaskCommitHashes", update: func(s *store.Store, id uuid.UUID) error {
			return s.UpdateTaskCommitHashes(ctx, id, map[string]string{"/repo": text})
		}},
		{name: "UpdateTaskBaseCommitHashes", update: func(s *store.Store, id uuid.UUID) error {
			return s.UpdateTaskBaseCommitHashes(ctx, id, map[string]string{"/repo": text})
		}},
		{name: "UpdateTaskTestRun", update: func(s *store.Store, id uuid.UUID) error {
			return s.UpdateTaskTestRun(ctx, id, true, "fail")
		}},
		{name: "UpdateTaskPendingTestFeedback", update: func(s *store.Store, id uuid.UUID) error {
			return s.UpdateTaskPendingTestFeedback(ctx, id, text)
		}},
		{name: "IncrementTestFailCount", update: func(s *store.Store, id uuid.UUID) error {
			return s.IncrementTestFailCount(ctx, id)
		}},
		{name: "SetTaskFailureCategory", update: func(s *store.Store, id uuid.UUID) error {
			return s.SetTaskFailureCategory(ctx, id, store.FailureCategoryTimeout)
		}},
		{name: "UpdateTaskCommitMessage", update: func(s *store.Store, id uuid.UUID) error {
			return s.UpdateTaskCommitMessage(ctx, id, text)
		}},
		{name: "UpdateTaskSnapshotDiffs", update: func(s *store.Store, id uuid.UUID) error {
			return s.UpdateTaskSnapshotDiffs(ctx, id, map[string]string{"/repo": text})
		}},
		{name: "UpdateRefinementJob", update: func(s *store.Store, id uuid.UUID) error {
			return s.UpdateRefinementJob(ctx, id, &store.RefinementJob{ID: text})
		}},
		{name: "StartRefinementJobIfIdle", update: func(s *store.Store, id uuid.UUID) error {
			return s.StartRefinementJobIfIdle(ctx, id, &store.RefinementJob{ID: text})
		}},
		{name: "ApplyRefinement", update: func(s *store.Store, id uuid.UUID) error {
			return s.ApplyRefinement(ctx, id, text, store.RefinementSession{ID: text})
		}},
		{name: "MarkTurnTruncated", update: func(s *store.Store, id uuid.UUID) error {
			return s.MarkTurnTruncated(ctx, id, number)
		}},
		{name: "AutoRetryTask", status: store.TaskStatusFailed, update: func(s *store.Store, id uuid.UUID) error {
			return s.AutoRetryTask(ctx, id)
		}},
		{name: "RecordFetchFailure", update: func(s *store.Store, id uuid.UUID) error {
			return s.RecordFetchFailure(ctx, id, text)
		}},
	}

	for _, u := range updates {
		t.Run(u.name, func(t *testing.T) {
			files, err := store.NewFilesystemBackend(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			disk := &fullDisk{FilesystemBackend: files}
			s, err := storetest.NewStore(t, disk)
			if err != nil {
				t.Fatal(err)
			}
			opts := store.TaskCreateOptions{Prompt: "original", Timeout: 5}
			if u.routine {
				opts.Kind = store.TaskKindRoutine
			}
			task, err := s.CreateTaskWithOptions(ctx, opts)
			if err != nil {
				t.Fatal(err)
			}
			if u.status != "" {
				if err := s.ForceUpdateTaskStatus(ctx, task.ID, u.status); err != nil {
					t.Fatal(err)
				}
			}
			if err := s.SetTaskFailureCategory(ctx, task.ID, store.FailureCategorySyncError); err != nil {
				t.Fatal(err)
			}
			before := look(t, s, task.ID)
			sub, deltas := s.Subscribe()
			defer s.Unsubscribe(sub)

			disk.full.Store(true)
			if err := u.update(s, task.ID); !errors.Is(err, errDiskFull) {
				t.Fatalf("update answered %v, want %v", err, errDiskFull)
			}

			if after := look(t, s, task.ID); !reflect.DeepEqual(after, before) {
				t.Errorf("after the failed save:\n got %+v\nwant %+v", after, before)
			}
			select {
			case d := <-deltas:
				t.Errorf("a change was announced that was not stored: %+v", d.Value.Task)
			default:
			}
		})
	}
}

// view is what readers of the store can see of one task.
type view struct {
	task     store.Task
	columns  map[store.TaskStatus]int
	findable bool // under the text the updates write
}

func look(t *testing.T, s *store.Store, id uuid.UUID) view {
	t.Helper()
	ctx := context.Background()
	task, err := s.GetTask(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	columns := map[store.TaskStatus]int{}
	for _, status := range []store.TaskStatus{
		store.TaskStatusBacklog, store.TaskStatusInProgress, store.TaskStatusWaiting,
		store.TaskStatusDone, store.TaskStatusFailed, store.TaskStatusCancelled,
	} {
		columns[status] = s.CountByStatus(status)
	}
	found, err := s.SearchTasks(ctx, "changed")
	if err != nil {
		t.Fatal(err)
	}
	return view{task: *task, columns: columns, findable: len(found) > 0}
}
