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
	"latere.ai/x/wallfacer/internal/comments"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/hooks"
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
	ID                uuid.UUID
	Title             string // empty: one is generated from the prompt
	Prompt            string
	Files             []attachment.Source // the task takes them into its folder
	Criteria          string
	Budget            Budget
	MountWorktrees    bool
	Kind              TaskKind
	FlowID            string // slug of a flow; empty is flow.Usual
	Tags              []string
	Sandbox           harness.ID
	SandboxByActivity map[SandboxActivity]harness.ID
	ScheduledAt       *time.Time
	DependsOn         []string
	SpecSourcePath    string
	SpecSourceFolder  string // the workspace folder that SpecSourcePath is relative to
	Project           string // the one that the task belongs to
	NoteID            string // the note that proposed the task
	FromChat          *ChatOrigin
	FromEvent         *EventOrigin
	About             *About // what outside of this computer the task is for
	ModelOverride     string

	// Routine fields — only meaningful when Kind == TaskKindRoutine. Ignored
	// for any other Kind.
	RoutineIntervalSeconds int
	RoutineDaily           *schedule.Daily // in place of the interval
	RoutineEnabled         bool
	RoutineSpawnFlow       string // flow slug

	// Principal / org attribution. Empty on anonymous / local calls;
	// populated at the handler boundary from auth.PrincipalFromContext.
	CreatedBy string
	OrgID     string

	// Told names what the prompt tells of work on its host, see Message.News.
	Told []string
	// Comments are the threads that the prompt puts into words.
	Comments []comments.Asked

	// Work is what the task has before an agent begins with it.
	Work Work
	// TakesBack is the task whose work this one undoes.
	TakesBack *uuid.UUID
	// Syncs is what the work brings together.
	Syncs *Syncs
	// Shared ties the task to the board of a team.
	Shared *Shared
	// FromHook is the moment whose hook has made the task.
	FromHook hooks.Moment
	// Part is set for the kind TaskKindPart.
	Part *Part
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
	for _, task := range tasks { // now that those are there which it comes after
		s.recount(task)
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

// saveOnTop stores new tasks at the top of the backlog, and parts after those that their lead
// has. The caller holds s.mu.
func (s *Store) saveOnTop(tasks []*Task) error {
	top, placed := 0, false
	parts := map[uuid.UUID]int{}
	for _, t := range s.tasks {
		switch {
		case t.IsPart():
			parts[t.Part.Lead] = max(parts[t.Part.Lead], t.Position+1)
		case t.Status == TaskStatusBacklog && (!placed || t.Position < top):
			top, placed = t.Position, true
		}
	}
	for _, task := range tasks {
		if task.IsPart() {
			task.Position = parts[task.Part.Lead]
			parts[task.Part.Lead]++
		} else {
			if placed {
				top--
			}
			placed = true
			task.Position = top
		}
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
		ID:               id,
		Title:            opts.Title,
		Prompt:           opts.Prompt,
		Criteria:         opts.Criteria,
		Status:           TaskStatusBacklog,
		ExecutionAttempt: 1,
		Turns:            0,
		Budget:           opts.Budget,
		MountWorktrees:   opts.MountWorktrees,
		Kind:             opts.Kind,
		FlowID:           opts.FlowID,
		CreatedAt:        now,
		UpdatedAt:        now,
		AutoRetryBudget:  maps.Clone(defaultAutoRetryBudget),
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
	task.Project, task.NoteID = opts.Project, opts.NoteID
	if opts.FromChat != nil {
		task.FromChat = new(*opts.FromChat)
	}
	if opts.FromEvent != nil {
		task.FromEvent = new(*opts.FromEvent)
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

	// ScheduledAt: copy to avoid aliasing the caller's pointer.
	if opts.ScheduledAt != nil {
		ts := *opts.ScheduledAt
		task.ScheduledAt = &ts
	}

	task.ModelOverride = modelOverride(opts.ModelOverride)

	task.Told = slices.Clone(opts.Told)
	task.Comments = comments.Numbers(opts.Comments)
	task.TakesBack = opts.TakesBack
	if opts.Syncs != nil {
		task.Syncs = new(*opts.Syncs)
	}
	task.FromHook = opts.FromHook
	if opts.Kind == TaskKindPart && opts.Part != nil {
		task.Part = new(*opts.Part)
	}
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

// DeleteTask soft-deletes a task by writing a tombstone.json marker, and its parts with it.
// The task directory is retained on disk; the task is moved from s.tasks to
// s.deleted so it no longer appears in ListTasks but can be restored.
// reason is optional human-readable context for why the task was deleted.
// After the tombstone is written, any non-terminal tasks that depend on id have
// id removed from their DependsOn list so they are no longer permanently blocked.
func (s *Store) DeleteTask(ctx context.Context, id uuid.UUID, reason string) error {
	tombData, err := json.Marshal(Tombstone{DeletedAt: time.Now(), Reason: reason}, jsonopt.Write)
	if err != nil {
		return fmt.Errorf("marshal tombstone: %w", err)
	}
	if err := s.moveToTrash(id, tombData); err != nil {
		return err
	}
	// Clean up orphaned dependencies: any backlog/in_progress/waiting/failed task
	// that listed id in DependsOn is now permanently blocked, so remove id from
	// each dependent's DependsOn slice.
	s.removeOrphanedDependents(ctx, id)
	return nil
}

// moveToTrash marks a task and its parts as deleted, all of them or none.
func (s *Store) moveToTrash(id uuid.UUID, tombstone []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.tasks[id]
	if !ok {
		return fmt.Errorf("%w: %s", ErrTaskNotFound, id)
	}
	all := append(partsIn(s.tasks, id), t) // the task last: without its mark, all of them are back
	for i, t := range all {
		if err := s.backend.SaveBlob(t.ID, tombstoneKey, tombstone); err != nil {
			for _, marked := range all[:i] {
				if undoErr := s.backend.DeleteBlob(marked.ID, tombstoneKey); undoErr != nil {
					logger.Store.Error("a part is deleted without its task", "part", marked.ID, "error", undoErr)
				}
			}
			return fmt.Errorf("write tombstone: %w", err)
		}
	}
	for _, t := range all {
		s.removeFromStatusIndex(t.Status, t.ID)
		delete(s.tasks, t.ID)
		delete(s.searchIndex, t.ID)
		s.deleted[t.ID] = t
		s.notify(t, true) // task-deleted delta — SSE clients work unchanged
	}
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
// permanently blocked by the auto-promoter's dependency check. Its parts that are not over
// are cancelled before it.
func (s *Store) CancelTask(ctx context.Context, id uuid.UUID) error {
	for _, part := range s.PartsOf(ctx, id) {
		if part.Status.IsFinished() {
			continue
		}
		if err := s.ForceUpdateTaskStatus(ctx, part.ID, TaskStatusCancelled); err != nil {
			return fmt.Errorf("cancel the part %q: %w", part.Part.Name, err)
		}
	}
	if err := s.ForceUpdateTaskStatus(ctx, id, TaskStatusCancelled); err != nil {
		return err
	}
	s.removeOrphanedDependents(ctx, id)
	return nil
}

// ListDeletedTasks returns all soft-deleted (tombstoned) tasks sorted by UpdatedAt DESC,
// without their parts.
func (s *Store) ListDeletedTasks(ctx context.Context) ([]Task, error) {
	return slices.DeleteFunc(s.ListDeletedWork(ctx), func(t Task) bool { return t.IsPart() }), nil
}

// ListDeletedWork is ListDeletedTasks with the parts of the tasks.
func (s *Store) ListDeletedWork(_ context.Context) []Task {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Task, 0, len(s.deleted))
	for _, t := range s.deleted {
		out = append(out, deepCloneTask(t))
	}
	slices.SortFunc(out, func(a, b Task) int {
		return b.UpdatedAt.Compare(a.UpdatedAt)
	})
	return out
}

// ErrNotDeleted refuses to restore a task that is not among the deleted ones.
var ErrNotDeleted = errors.New("the task is not deleted")

// RestoreTask removes the tombstones from a soft-deleted task and its parts, moving them back
// into the active task map so the task reappears in ListTasks.
func (s *Store) RestoreTask(_ context.Context, id uuid.UUID) error {
	all, err := s.inTrash(id)
	if err != nil {
		return err
	}
	// Disk I/O and CPU work outside the write lock. Loading oversight text
	// can be slow for tasks with large oversight files, so keeping this
	// outside the lock avoids blocking all concurrent readers.
	entries := make([]indexedTaskText, len(all))
	for i, t := range all {
		oversightRaw, _ := s.LoadOversightText(t.ID)
		entries[i] = buildIndexEntry(t, oversightRaw)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	// Re-check under the write lock to guard against a concurrent Restore or
	// Purge that may have removed the task from s.deleted between the read
	// lock above and now.
	if _, ok := s.deleted[id]; !ok {
		return fmt.Errorf("%w: %s", ErrNotDeleted, id)
	}
	for i, t := range all {
		if _, ok := s.deleted[t.ID]; !ok {
			continue
		}
		if err := s.backend.DeleteBlob(t.ID, tombstoneKey); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove tombstone: %w", err)
		}
		delete(s.deleted, t.ID)
		s.tasks[t.ID] = t
		s.addToStatusIndex(t.Status, t.ID)
		s.searchIndex[t.ID] = entries[i]
		s.notify(t, false)
		s.recount(t)
	}
	return nil
}

// inTrash returns a deleted task, and its parts after it.
func (s *Store) inTrash(id uuid.UUID) ([]*Task, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	t, ok := s.deleted[id]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrNotDeleted, id)
	}
	return append([]*Task{t}, partsIn(s.deleted, id)...), nil
}

// tombstoneKey is the file that marks a task as deleted.
const tombstoneKey = "tombstone.json"

// readTombstone reads when a deleted task was deleted, and why.
func (s *Store) readTombstone(id uuid.UUID) (Tombstone, error) {
	raw, err := s.backend.ReadBlob(id, tombstoneKey)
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
