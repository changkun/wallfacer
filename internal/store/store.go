// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/pubsub"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/bell"
	"latere.ai/x/wallfacer/internal/pkg/envvar"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// indexedTaskText holds pre-lowercased searchable text for a single task.
// It is kept in sync with task mutations so that SearchTasks can perform
// in-memory matching without per-query disk I/O or repeated lowercasing.
type indexedTaskText struct {
	title        string // strings.ToLower(task.Title)
	prompt       string // strings.ToLower(task.Prompt)
	tags         string // strings.ToLower(strings.Join(task.Tags, " "))
	oversight    string // strings.ToLower(oversightRaw)
	oversightRaw string // original oversight text for snippet generation
}

// buildIndexEntry creates an indexedTaskText from a task and its raw oversight text.
// oversightRaw should be the concatenated phase titles/summaries (not lowercased).
func buildIndexEntry(t *Task, oversightRaw string) indexedTaskText {
	return indexedTaskText{
		title:        strings.ToLower(t.Title),
		prompt:       strings.ToLower(t.Prompt),
		tags:         strings.ToLower(strings.Join(t.Tags, " ")),
		oversight:    strings.ToLower(oversightRaw),
		oversightRaw: oversightRaw,
	}
}

// Store is the in-memory task database backed by per-task directory persistence.
// All mutations are atomic (temp-file + rename) and guarded by a RWMutex.
type Store struct {
	mu      sync.RWMutex
	dir     string
	backend StorageBackend
	// released has what ran after a release, which belongs to no task.
	released *Released
	closed   atomic.Bool
	tasks    map[uuid.UUID]*Task
	deleted  map[uuid.UUID]*Task // tombstoned tasks (soft-deleted, not yet purged)
	events   map[uuid.UUID][]TaskEvent
	nextSeq  map[uuid.UUID]int // next event sequence number to assign per task

	// tasksByStatus is a secondary index from status → set of task IDs.
	// It enables O(1) CountByStatus and O(k) ListTasksByStatus (where k is the
	// count for that status) instead of O(n) full-map scans.
	// Always accessed under s.mu (read or write lock). Inner maps are never nil
	// after initialization — use addToStatusIndex / removeFromStatusIndex.
	tasksByStatus map[TaskStatus]map[uuid.UUID]struct{}

	// searchIndex holds pre-lowercased text for fast in-memory search.
	// Entries are created/updated in all task mutation methods and in
	// SaveOversight. Guarded by mu.
	searchIndex map[uuid.UUID]indexedTaskText

	// hub is the generic pub/sub hub for task change notifications.
	// Every mutation that persists a task also calls hub.Publish via notify().
	hub         *pubsub.Hub[TaskDelta]
	subscribers atomic.Int64
	// comments tells that a thread on a file of the workspace has changed.
	comments bell.Bell
	// changed tells after each change of a task.
	changed bell.Bell
	// openID tells this opening of the store from every other.
	openID string

	// Payload pruning limits. A value of 0 disables pruning for that field.
	// Configured at startup from environment variables with fallback to the
	// Default* constants in models.go.
	retryHistoryLimit  int
	promptHistoryLimit int

	// maxTurnOutputBytes is the effective per-turn output size limit read from
	// WALLFACER_MAX_TURN_OUTPUT_BYTES. 0 means unlimited.
	maxTurnOutputBytes int

	// compactWg tracks background compaction goroutines so tests can wait
	// for them to finish before cleaning up temp directories.
	compactWg sync.WaitGroup

	// eventsLoaded tracks which tasks have had their events loaded into
	// memory. Tasks in terminal states (done, failed, cancelled) skip
	// event loading at startup and are loaded lazily on first access.
	// This avoids reading potentially large trace files for completed
	// tasks that are unlikely to be queried during normal operation.
	eventsLoaded map[uuid.UUID]bool

	// unread are the folders of the tasks that could not be read. It does not change.
	unread []string

	// OnDone is an optional callback invoked after a task transitions to
	// TaskStatusDone. It runs outside the store lock in a fire-and-forget
	// goroutine so it must not access store internals. The Task is a
	// deep copy; mutations have no effect on store state.
	OnDone func(Task)
}

// NewStore creates a Store backed by the given StorageBackend, loading all
// existing tasks from the backend into memory.
func NewStore(backend StorageBackend) (*Store, error) {
	s := &Store{
		backend:            backend,
		openID:             uuid.NewString(),
		tasks:              make(map[uuid.UUID]*Task),
		deleted:            make(map[uuid.UUID]*Task),
		events:             make(map[uuid.UUID][]TaskEvent),
		nextSeq:            make(map[uuid.UUID]int),
		eventsLoaded:       make(map[uuid.UUID]bool),
		tasksByStatus:      make(map[TaskStatus]map[uuid.UUID]struct{}),
		searchIndex:        make(map[uuid.UUID]indexedTaskText),
		hub:                pubsub.NewHub[TaskDelta](),
		retryHistoryLimit:  envvar.Or("WALLFACER_RETRY_HISTORY_LIMIT", constants.DefaultRetryHistoryLimit, strconv.Atoi),
		promptHistoryLimit: envvar.Or("WALLFACER_PROMPT_HISTORY_LIMIT", constants.DefaultPromptHistoryLimit, strconv.Atoi),
		maxTurnOutputBytes: envvar.Or("WALLFACER_MAX_TURN_OUTPUT_BYTES", constants.DefaultMaxTurnOutputBytes, strconv.Atoi),
	}

	if b, ok := backend.(interface{ Dir() string }); ok {
		s.dir = b.Dir()
	}
	s.released = openReleased(s.dir)

	if err := s.loadAll(); err != nil {
		return nil, fmt.Errorf("load store: %w", err)
	}

	// Build the secondary status index from the tasks loaded above.
	for id, t := range s.tasks {
		s.addToStatusIndex(t.Status, id)
	}
	for _, t := range s.tasks {
		if lead := s.leadOf(t); lead != nil {
			lead.Parts = s.countParts(lead.ID)
			s.call(lead)
		}
	}

	return s, nil
}

// ErrTaskNotFound is returned for a task that does not exist or was deleted.
var ErrTaskNotFound = errors.New("task not found")

// NewFileStore creates a Store backed by a FilesystemBackend rooted at dir.
// This is the standard constructor for local deployments.
func NewFileStore(dir string) (*Store, error) {
	backend, err := NewFilesystemBackend(dir)
	if err != nil {
		return nil, err
	}
	return NewStore(backend)
}

// Close marks the store as closed and drains any in-flight background
// compaction before returning, so callers can remove the data directory (a
// test's t.TempDir, a workspace swap) without racing a compaction write.
//
// Ordering matters and is the reason Close is not just a flag set:
//   - s.mu is taken to publish the closed flag. scheduleTerminalCompaction
//     runs under s.mu and checks the flag before compactWg.Add, so once Close
//     has published it no new compaction can start. This is what prevents a
//     late Add(1) from racing the Wait below.
//   - s.mu is released BEFORE WaitCompaction. The compaction goroutine takes
//     s.mu.RLock while running, so waiting under the write lock would deadlock.
func (s *Store) Close() {
	s.mu.Lock()
	s.closed.Store(true)
	s.mu.Unlock()
	s.compactWg.Wait()
}

// IsClosed reports whether Close has been called on this store.
func (s *Store) IsClosed() bool { return s.closed.Load() }

// WaitCompaction blocks until all background compaction goroutines finish.
func (s *Store) WaitCompaction() { s.compactWg.Wait() }

// addToStatusIndex inserts id into tasksByStatus[status].
// Must be called while s.mu is held for writing.
func (s *Store) addToStatusIndex(status TaskStatus, id uuid.UUID) {
	if s.tasksByStatus[status] == nil {
		s.tasksByStatus[status] = make(map[uuid.UUID]struct{})
	}
	s.tasksByStatus[status][id] = struct{}{}
}

// removeFromStatusIndex removes id from tasksByStatus[status].
// Must be called while s.mu is held for writing.
func (s *Store) removeFromStatusIndex(status TaskStatus, id uuid.UUID) {
	delete(s.tasksByStatus[status], id)
}

// ReadBlob reads a named blob for a task, delegating to the storage backend.
func (s *Store) ReadBlob(taskID uuid.UUID, key string) ([]byte, error) {
	return s.backend.ReadBlob(taskID, key)
}

// ListBlobs returns blob keys for a task matching a prefix, delegating to the backend.
func (s *Store) ListBlobs(taskID uuid.UUID, prefix string) ([]string, error) {
	return s.backend.ListBlobs(taskID, prefix)
}

// DataDir returns the root data directory path for this store.
func (s *Store) DataDir() string {
	return s.dir
}

// UnreadTasks returns the folders of the tasks that were there when the store was opened and
// could not be read. No list has these tasks.
func (s *Store) UnreadTasks() []string { return slices.Clone(s.unread) }

// loadAll delegates to the backend to load all tasks, then populates
// in-memory maps (tombstone detection, search index, event loading).
func (s *Store) loadAll() error {
	allTasks, unread, err := s.backend.LoadAll()
	if err != nil {
		return err
	}
	s.unread = unread

	for _, task := range allTasks {
		// Title agents and hooks do not survive a server restart.
		task.TitleGenerating = false
		stopHooks(task.Hooks)
		id := task.ID

		// Check for a tombstone marker; if present this task is soft-deleted.
		// Soft-deleted tasks are kept in s.deleted (not s.tasks) so they are
		// excluded from ListTasks but can still be restored or purged. The
		// presence of the marker is authoritative: a corrupt/unparseable
		// tombstone still means deleted, otherwise a soft-deleted task would
		// resurrect as live on restart (and could be picked up by the
		// auto-promoter). Parsing only populates metadata.
		if tombRaw, err := s.backend.ReadBlob(id, tombstoneKey); err == nil {
			var tomb Tombstone
			if perr := json.Unmarshal(tombRaw, &tomb, jsonopt.Read); perr != nil {
				logger.Store.Warn("startup: corrupt tombstone, keeping task soft-deleted",
					"task", id, "error", perr)
			}
			s.deleted[id] = task
			continue
		}

		// Prune oversized slices on load so the in-memory task is bounded from
		// the first read.
		s.pruneTaskPayload(task)
		if task.Status == TaskStatusWaiting { // an earlier version has not counted
			s.countEvidence(task)
		}

		// Build search index entry. Oversight read errors are non-fatal.
		oversightRaw, oversightErr := s.LoadOversightText(id)
		if oversightErr != nil && !os.IsNotExist(oversightErr) {
			logger.Store.Warn("startup: failed to load oversight for search index",
				"task", id, "error", oversightErr)
		}
		indexEntry := buildIndexEntry(task, oversightRaw)

		s.tasks[id] = task
		s.searchIndex[id] = indexEntry

		// Eagerly load events only for tasks that may still be active. One whose
		// history cannot be read is shown all the same, and so are the others.
		if !isTerminalStatus(task.Status) && !task.Archived {
			if err := s.loadEvents(id); err != nil {
				logger.Store.Error("the history of a task cannot be read", "task", id, "error", err)
			}
		}
	}

	return nil
}

// isTerminalStatus reports whether a task status indicates the task is
// no longer executing and will not produce new events without explicit
// user action (retry/resume).
func isTerminalStatus(status TaskStatus) bool {
	switch status {
	case TaskStatusDone, TaskStatusFailed, TaskStatusCancelled:
		return true
	}
	return false
}

// mutateTask changes one task: fn edits it, the result is saved, and
// subscribers are told. When fn or the save fails, nothing has changed.
// fn must not take s.mu.
func (s *Store) mutateTask(id uuid.UUID, fn func(t *Task) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := s.applyLocked(id, fn)
	if err != nil {
		return err
	}
	s.notify(t, false)
	return nil
}

// annotate changes what is noted at a task and is no part of its work. It is saved like
// every change, but since when the task stands as it does is left as it was.
func (s *Store) annotate(id uuid.UUID, fn func(t *Task)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := s.replaceLocked(id, func(t *Task) error { fn(t); return nil })
	if err != nil {
		return err
	}
	s.notify(t, false)
	return nil
}

// applyLocked is replaceLocked for a change of the work, which is dated.
func (s *Store) applyLocked(id uuid.UUID, fn func(t *Task) error) (*Task, error) {
	return s.replaceLocked(id, func(t *Task) error {
		err := fn(t)
		t.dateChange(time.Now())
		return err
	})
}

// dateChange says when a task was changed. Two changes never have the same time, because the
// time tells whether a task is still as somebody has seen it, and the clock of Windows can
// stand still for longer than a change takes.
func (t *Task) dateChange(now time.Time) {
	if !now.After(t.UpdatedAt) {
		now = t.UpdatedAt.Add(time.Microsecond)
	}
	t.UpdatedAt = now
}

// replaceLocked runs fn on a copy of the task, saves the copy, and only then
// makes it the task that readers see, together with its places in the status
// and search indexes. The caller holds s.mu for writing and notifies
// subscribers.
func (s *Store) replaceLocked(id uuid.UUID, fn func(t *Task) error) (*Task, error) {
	current, ok := s.tasks[id]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrTaskNotFound, id)
	}
	next := deepCloneTask(current)
	if err := fn(&next); err != nil {
		return nil, err
	}
	if standsAnew(current, &next) {
		s.countEvidence(&next)
	}
	s.call(&next)
	if err := s.saveTask(&next); err != nil {
		return nil, err
	}
	s.tasks[id] = &next
	if next.Status != current.Status {
		s.removeFromStatusIndex(current.Status, id)
		s.addToStatusIndex(next.Status, id)
	}
	s.reindexLocked(current, &next)
	s.recount(&next)
	return &next, nil
}

// reindexLocked updates the search text of the fields that differ between two
// versions of a task. The oversight text is not part of the task and stays.
func (s *Store) reindexLocked(before, after *Task) {
	entry, ok := s.searchIndex[after.ID]
	if !ok {
		return
	}
	if after.Title != before.Title {
		entry.title = strings.ToLower(after.Title)
	}
	if after.Prompt != before.Prompt {
		entry.prompt = strings.ToLower(after.Prompt)
	}
	if !slices.Equal(after.Tags, before.Tags) {
		entry.tags = strings.ToLower(strings.Join(after.Tags, " "))
	}
	s.searchIndex[after.ID] = entry
}

// loadEvents has the backend read all events of a task, unless they are in memory. A
// history that cannot be read is an error each time and is not taken for an empty one: new
// events would get the numbers of those in it, and packing them would write over it. The
// caller holds s.mu for writing.
func (s *Store) loadEvents(id uuid.UUID) error {
	if s.eventsLoaded[id] {
		return nil
	}
	events, maxSeq, err := s.backend.LoadEvents(id)
	if err != nil {
		return fmt.Errorf("read the history of the task: %w", err)
	}
	s.events[id] = events
	s.nextSeq[id] = int(maxSeq) + 1
	s.eventsLoaded[id] = true
	return nil
}
