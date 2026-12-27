// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/schedule"
)

// defaultAutoRetryBudget is how often a failure of each kind is retried without
// a person asking for it. A new task starts with it, and so does a task that a
// person retries.
var defaultAutoRetryBudget = map[FailureCategory]int{
	FailureCategoryContainerCrash: 2,
	FailureCategorySyncError:      2,
	FailureCategoryWorktree:       1,
}

// TaskCreateOptions holds parameters for creating a new task.
type TaskCreateOptions struct {
	// ID is an optional pre-assigned UUID. When zero, a new UUID is generated.
	ID             uuid.UUID
	Title          string // empty: one is generated from the prompt
	Prompt         string
	Files          []attachment.Source // the task takes them into its folder
	Criteria       string
	Timeout        int
	MountWorktrees bool
	Kind           TaskKind
	// FlowID is the slug of the flow this task runs against. Empty means
	// the runner's legacy Kind→Flow resolver picks the default ("implement").
	FlowID             string
	Tags               []string
	Sandbox            harness.ID
	SandboxByActivity  map[SandboxActivity]harness.ID
	MaxCostUSD         float64
	MaxInputTokens     int
	ScheduledAt        *time.Time
	DependsOn          []string
	SpecSourcePath     string
	SpecSourceFolder   string // the workspace folder that SpecSourcePath is relative to
	NoteID             string // the note that proposed the task
	FromChat           *ChatOrigin
	About              *About // what outside of this computer the task is for
	ModelOverride      string
	CustomPassPatterns []string
	CustomFailPatterns []string

	// Routine fields — only meaningful when Kind == TaskKindRoutine. Ignored
	// for any other Kind.
	RoutineIntervalSeconds int
	RoutineDaily           *schedule.Daily // in place of the interval
	RoutineEnabled         bool
	RoutineSpawnKind       TaskKind // legacy; prefer RoutineSpawnFlow
	RoutineSpawnFlow       string   // flow slug; wins over SpawnKind

	// Principal / org attribution. Empty on anonymous / local calls;
	// populated at the handler boundary from auth.PrincipalFromContext.
	CreatedBy string
	OrgID     string

	// Told names what the prompt tells of work on its host, see Message.News.
	Told []string

	// Work is what the task has before an agent begins with it.
	Work Work
	// TakesBack is the task whose work this one undoes.
	TakesBack *uuid.UUID
	// Shared ties the task to the board of a team.
	Shared *Shared
}

// Work is what a task has in its repositories, by folder.
type Work struct {
	Branch    string
	Worktrees map[string]string
	Targets   map[string]string  // the branches that it goes back onto
	Pulls     map[string]PullRef // those that it is in already
}

// CreateTaskWithOptions creates a new backlog task in a single atomic write.
// All fields in opts are normalized (sandbox maps, budget clamps) and persisted
// together, so no watcher or SSE subscriber can observe a partially-initialized
// task.  notify is called exactly once.
func (s *Store) CreateTaskWithOptions(ctx context.Context, opts TaskCreateOptions) (*Task, error) {
	tasks, err := s.CreateTasks(ctx, []TaskCreateOptions{opts})
	if err != nil {
		return nil, err
	}
	return &tasks[0], nil
}

// CreateTasks creates several backlog tasks, each above the one before it, or
// none when one of them cannot be saved.
func (s *Store) CreateTasks(_ context.Context, opts []TaskCreateOptions) ([]Task, error) {
	tasks := make([]*Task, len(opts))
	for i := range opts {
		tasks[i] = newTask(opts[i])
	}
	// Before the store is locked, because a disk without links copies the files.
	err := s.makeRoom(tasks, opts)

	s.mu.Lock()
	defer s.mu.Unlock()
	if err == nil {
		err = s.saveOnTop(tasks)
	}
	if err != nil {
		for _, task := range tasks {
			if rmErr := s.backend.RemoveTask(task.ID); rmErr != nil {
				logger.Store.Error("remove a task that was not created", "task", task.ID, "error", rmErr)
			}
		}
		return nil, err
	}

	created := make([]Task, len(tasks))
	for i, task := range tasks {
		s.tasks[task.ID] = task
		s.addToStatusIndex(task.Status, task.ID)
		s.events[task.ID] = nil
		s.nextSeq[task.ID] = 1
		s.eventsLoaded[task.ID] = true
		s.searchIndex[task.ID] = buildIndexEntry(task, "")
		s.notify(task, false)
		created[i] = deepCloneTask(task)
	}
	return created, nil
}

// makeRoom makes the folder of each new task, with its files in it.
func (s *Store) makeRoom(tasks []*Task, opts []TaskCreateOptions) error {
	for i, task := range tasks {
		err := s.backend.Init(task.ID)
		if err == nil {
			task.Files, err = s.FilesOf(task.ID).Add(opts[i].Files)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// saveOnTop stores new tasks at the top of the backlog. The caller holds s.mu.
func (s *Store) saveOnTop(tasks []*Task) error {
	top, placed := 0, false
	for _, t := range s.tasks {
		if t.Status == TaskStatusBacklog && (!placed || t.Position < top) {
			top, placed = t.Position, true
		}
	}
	for _, task := range tasks {
		if placed {
			top--
		}
		placed = true
		task.Position = top
		if err := s.saveTask(task); err != nil {
			return err
		}
	}
	return nil
}

// newTask returns the task that opts describe, without a position.
func newTask(opts TaskCreateOptions) *Task {
	id := opts.ID
	if id == (uuid.UUID{}) {
		id = uuid.New()
	}

	now := time.Now()

	task := &Task{
		SchemaVersion:   constants.CurrentTaskSchemaVersion,
		ID:              id,
		Title:           opts.Title,
		Prompt:          opts.Prompt,
		Criteria:        opts.Criteria,
		Status:          TaskStatusBacklog,
		Turns:           0,
		Timeout:         clampTimeout(opts.Timeout),
		MountWorktrees:  opts.MountWorktrees,
		Kind:            opts.Kind,
		FlowID:          opts.FlowID,
		CreatedAt:       now,
		UpdatedAt:       now,
		AutoRetryBudget: maps.Clone(defaultAutoRetryBudget),
	}

	// Tags: deep-copy to protect store state from caller mutation.
	if len(opts.Tags) > 0 {
		task.Tags = append([]string(nil), opts.Tags...)
	}

	// DependsOn: deep-copy.
	if len(opts.DependsOn) > 0 {
		task.DependsOn = append([]string(nil), opts.DependsOn...)
	}

	task.SpecSourcePath = opts.SpecSourcePath
	task.SpecSourceFolder = opts.SpecSourceFolder
	task.NoteID = opts.NoteID
	if opts.FromChat != nil {
		task.FromChat = new(*opts.FromChat)
	}
	if opts.About != nil {
		task.About = new(*opts.About)
	}

	// Sandbox.
	if opts.Sandbox != "" {
		task.Sandbox = harness.NormalizeID(string(opts.Sandbox))
	}

	// SandboxByActivity: normalize (validates keys, strips invalid entries).
	if len(opts.SandboxByActivity) > 0 {
		task.SandboxByActivity = normalizeSandboxByActivity(opts.SandboxByActivity)
	}

	// Budget limits: clamp negatives to 0 (0 means unlimited).
	if opts.MaxCostUSD < 0 {
		task.MaxCostUSD = 0
	} else {
		task.MaxCostUSD = opts.MaxCostUSD
	}
	task.MaxInputTokens = max(opts.MaxInputTokens, 0)

	// ScheduledAt: copy to avoid aliasing the caller's pointer.
	if opts.ScheduledAt != nil {
		ts := *opts.ScheduledAt
		task.ScheduledAt = &ts
	}

	task.ModelOverride = modelOverride(opts.ModelOverride)

	// CustomPassPatterns / CustomFailPatterns: deep-copy.
	if len(opts.CustomPassPatterns) > 0 {
		task.CustomPassPatterns = append([]string(nil), opts.CustomPassPatterns...)
	}
	if len(opts.CustomFailPatterns) > 0 {
		task.CustomFailPatterns = append([]string(nil), opts.CustomFailPatterns...)
	}

	task.Told = slices.Clone(opts.Told)
	task.TakesBack = opts.TakesBack
	task.Shared = opts.Shared.clone()
	task.BranchName, task.WorktreePaths = opts.Work.Branch, maps.Clone(opts.Work.Worktrees)
	task.Targets, task.Pulls = maps.Clone(opts.Work.Targets), maps.Clone(opts.Work.Pulls)

	// Principal / org attribution. Copied as-is; zero values (empty
	// strings) remain empty and JSON round-trips via omitempty.
	task.CreatedBy = opts.CreatedBy
	task.OrgID = opts.OrgID

	// Routine fields: only persisted when the kind matches so a misuse of
	// the options struct for a non-routine task doesn't accidentally set
	// schedule metadata that the engine would then try to act on.
	if opts.Kind == TaskKindRoutine {
		task.RoutineIntervalSeconds = opts.RoutineIntervalSeconds
		task.RoutineDaily = opts.RoutineDaily
		task.RoutineEnabled = opts.RoutineEnabled
		task.RoutineSpawnKind = opts.RoutineSpawnKind
		task.RoutineSpawnFlow = opts.RoutineSpawnFlow
	}

	return task
}

// normalizeSandboxByActivity validates and normalizes a sandbox-by-activity map.
// It lowercases and trims activity keys, validates them against the allowed set,
// parses sandbox type values, and drops invalid entries. Returns nil for an
// empty result so omitempty keeps JSON clean.
func normalizeSandboxByActivity(input map[SandboxActivity]harness.ID) map[SandboxActivity]harness.ID {
	if len(input) == 0 {
		return nil
	}
	allowed := make(map[SandboxActivity]struct{}, len(SandboxActivities))
	for _, key := range SandboxActivities {
		allowed[key] = struct{}{}
	}
	out := make(map[SandboxActivity]harness.ID)
	for k, v := range input {
		key := SandboxActivity(strings.ToLower(strings.TrimSpace(string(k))))
		if _, ok := allowed[key]; !ok {
			continue
		}
		val, ok := harness.ParseID(string(v))
		if !ok {
			continue
		}
		out[key] = val
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// DeleteTask soft-deletes a task by writing a tombstone.json marker.
// The task directory is retained on disk; the task is moved from s.tasks to
// s.deleted so it no longer appears in ListTasks but can be restored.
// reason is optional human-readable context for why the task was deleted.
// After the tombstone is written, any non-terminal tasks that depend on id have
// id removed from their DependsOn list so they are no longer permanently blocked.
func (s *Store) DeleteTask(ctx context.Context, id uuid.UUID, reason string) error {
	s.mu.Lock()

	t, ok := s.tasks[id]
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("%w: %s", ErrTaskNotFound, id)
	}
	tomb := Tombstone{DeletedAt: time.Now(), Reason: reason}
	tombData, err := json.Marshal(tomb, jsonopt.Write)
	if err != nil {
		s.mu.Unlock()
		return fmt.Errorf("marshal tombstone: %w", err)
	}
	if err := s.backend.SaveBlob(id, "tombstone.json", tombData); err != nil {
		s.mu.Unlock()
		return fmt.Errorf("write tombstone: %w", err)
	}
	s.removeFromStatusIndex(t.Status, id)
	delete(s.tasks, id)
	delete(s.searchIndex, id)
	s.deleted[id] = t
	s.notify(t, true) // task-deleted delta — SSE clients work unchanged
	s.mu.Unlock()

	// Clean up orphaned dependencies: any backlog/in_progress/waiting/failed task
	// that listed id in DependsOn is now permanently blocked, so remove id from
	// each dependent's DependsOn slice.
	s.removeOrphanedDependents(ctx, id)
	return nil
}

// removeOrphanedDependents finds all non-terminal tasks that depend on cancelledID
// and removes cancelledID from their DependsOn slices. This unblocks tasks whose
// only blocker was a task that is now cancelled or deleted.
func (s *Store) removeOrphanedDependents(ctx context.Context, cancelledID uuid.UUID) {
	deps, err := s.TasksDependingOn(ctx, cancelledID)
	if err != nil {
		logger.Store.Warn("orphan cleanup: list dependents", "task", cancelledID, "error", err)
		return
	}
	cancelledIDStr := cancelledID.String()
	for _, dep := range deps {
		if err := s.mutateTask(dep.ID, func(t *Task) error {
			updated := t.DependsOn[:0:0] // preserve nil if empty
			for _, idStr := range t.DependsOn {
				if idStr != cancelledIDStr {
					updated = append(updated, idStr)
				}
			}
			if len(updated) == 0 {
				t.DependsOn = nil
			} else {
				t.DependsOn = updated
			}
			return nil
		}); err != nil {
			logger.Store.Warn("orphan cleanup: remove dep", "dependent", dep.ID, "cancelled", cancelledID, "error", err)
		} else {
			logger.Store.Info("removed orphaned dependency", "dependent", dep.ID, "cancelled_dep", cancelledID)
		}
	}
}

// CancelTask moves a task to TaskStatusCancelled using ForceUpdateTaskStatus
// (which bypasses the normal state-machine transitions) and then removes the
// task's ID from the DependsOn list of any non-terminal tasks that reference it.
// Cancelled tasks can never reach done, so their dependents would otherwise be
// permanently blocked by the auto-promoter's dependency check.
func (s *Store) CancelTask(ctx context.Context, id uuid.UUID) error {
	if err := s.ForceUpdateTaskStatus(ctx, id, TaskStatusCancelled); err != nil {
		return err
	}
	s.removeOrphanedDependents(ctx, id)
	return nil
}

// ListDeletedTasks returns all soft-deleted (tombstoned) tasks sorted by UpdatedAt DESC.
func (s *Store) ListDeletedTasks(_ context.Context) ([]Task, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Task, 0, len(s.deleted))
	for _, t := range s.deleted {
		out = append(out, deepCloneTask(t))
	}
	slices.SortFunc(out, func(a, b Task) int {
		return b.UpdatedAt.Compare(a.UpdatedAt)
	})
	return out, nil
}

// ErrNotDeleted refuses to restore a task that is not among the deleted ones.
var ErrNotDeleted = errors.New("the task is not deleted")

// RestoreTask removes the tombstone from a soft-deleted task, moving it back
// into the active task map so it reappears in ListTasks.
// The method uses a two-phase locking strategy: first a read lock to snapshot
// the task and perform disk I/O (oversight text loading), then a write lock
// to apply the state change. The write lock re-checks the task still exists
// in s.deleted to guard against concurrent Restore or Purge calls.
func (s *Store) RestoreTask(_ context.Context, id uuid.UUID) error {
	// Snapshot the deleted task pointer under a brief read lock so the
	// oversight disk read and buildIndexEntry can run outside the write lock.
	s.mu.RLock()
	t, ok := s.deleted[id]
	if !ok {
		s.mu.RUnlock()
		return fmt.Errorf("%w: %s", ErrNotDeleted, id)
	}
	s.mu.RUnlock()

	// Disk I/O and CPU work outside the write lock. Loading oversight text
	// can be slow for tasks with large oversight files, so keeping this
	// outside the lock avoids blocking all concurrent readers.
	oversightRaw, _ := s.LoadOversightText(id)
	entry := buildIndexEntry(t, oversightRaw)

	s.mu.Lock()
	defer s.mu.Unlock()

	// Re-check under the write lock to guard against a concurrent Restore or
	// Purge that may have removed the task from s.deleted between the read
	// lock above and now.
	if _, ok := s.deleted[id]; !ok {
		return fmt.Errorf("%w: %s", ErrNotDeleted, id)
	}
	if err := s.backend.DeleteBlob(id, "tombstone.json"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove tombstone: %w", err)
	}
	delete(s.deleted, id)
	s.tasks[id] = t
	s.addToStatusIndex(t.Status, id)
	s.searchIndex[id] = entry
	s.notify(t, false)
	return nil
}

// readTombstone reads when a deleted task was deleted, and why.
func (s *Store) readTombstone(id uuid.UUID) (Tombstone, error) {
	raw, err := s.backend.ReadBlob(id, "tombstone.json")
	if err != nil {
		return Tombstone{}, err
	}
	var tomb Tombstone
	err = json.Unmarshal(raw, &tomb, jsonopt.Read)
	return tomb, err
}

// purgeTaskLocked permanently removes a tombstoned task's directory and all
// in-memory state. It can only be called on tasks already in s.deleted, and
// only while s.mu is held for writing, so the tombstone sweep in
// PurgeExpiredTombstones purges a batch under a single lock.
func (s *Store) purgeTaskLocked(id uuid.UUID) error {
	if _, ok := s.deleted[id]; !ok {
		return fmt.Errorf("no tombstoned task: %s", id)
	}
	if err := s.backend.RemoveTask(id); err != nil {
		return fmt.Errorf("purge task dir: %w", err)
	}
	delete(s.deleted, id)
	delete(s.events, id)
	delete(s.nextSeq, id)
	delete(s.eventsLoaded, id)
	return nil
}

// PurgeExpiredTombstones permanently removes all tombstoned tasks whose
// tombstone was written more than retentionDays days ago. It reads each
// tombstone file from disk to get the authoritative DeletedAt time, so that
// manually back-dated files are handled correctly. Errors for individual tasks
// are logged and skipped so a single bad file does not block the whole sweep.
func (s *Store) PurgeExpiredTombstones(retentionDays int) {
	threshold := time.Now().AddDate(0, 0, -retentionDays)

	s.mu.Lock()
	defer s.mu.Unlock()

	for id := range s.deleted {
		tomb, err := s.readTombstone(id)
		if err != nil {
			logger.Store.Warn("purge: read tombstone", "task", id, "error", err)
			continue
		}
		if tomb.DeletedAt.Before(threshold) {
			if err := s.purgeTaskLocked(id); err != nil {
				logger.Store.Warn("purge: remove task", "task", id, "error", err)
			} else {
				logger.Store.Info("purged expired tombstone", "task", id, "deleted_at", tomb.DeletedAt)
			}
		}
	}
}
