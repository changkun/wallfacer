// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"cmp"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/atomicfile"
	"latere.ai/x/pkg/ndjson"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// FilesystemBackend implements StorageBackend using per-task directories
// on the local filesystem. Each task gets a directory named by its UUID
// under the root data directory.
type FilesystemBackend struct {
	dir string // root data directory, e.g. ~/.wallfacer/data/<workspace-key>/
}

// NewFilesystemBackend creates a FilesystemBackend rooted at dir.
// The directory is created if it does not exist.
func NewFilesystemBackend(dir string) (*FilesystemBackend, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	return &FilesystemBackend{dir: dir}, nil
}

// Init creates the task directory and traces subdirectory.
func (b *FilesystemBackend) Init(taskID uuid.UUID) error {
	tracesDir := filepath.Join(b.dir, taskID.String(), "traces")
	return os.MkdirAll(tracesDir, 0755)
}

// LoadAll scans the data directory and returns all tasks found in task.json
// files. Tasks are parsed and migrated to the current schema version.
// Errors for individual tasks are logged and skipped.
func (b *FilesystemBackend) LoadAll() ([]*Task, error) {
	entries, err := os.ReadDir(b.dir)
	if err != nil {
		return nil, err
	}

	var tasks []*Task
	routines := 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if _, err := uuid.Parse(entry.Name()); err != nil {
			continue // skip non-UUID directories
		}

		taskPath := filepath.Join(b.dir, entry.Name(), "task.json")
		raw, err := os.ReadFile(taskPath)
		if err != nil {
			// A UUID directory without task.json is an incomplete task, not
			// corruption: Init creates the dir (and traces/) before SaveTask
			// writes task.json, and a partially-removed task can leave the
			// dir behind. Skip these quietly so a normal load doesn't spam
			// warnings; only genuine read failures warrant a warning.
			if errors.Is(err, os.ErrNotExist) {
				logger.Store.Debug("skipping task dir without task.json", "name", entry.Name())
				continue
			}
			logger.Store.Warn("skipping task", "name", entry.Name(), "error", err)
			continue
		}

		// Determine file mod time for defaulting missing timestamps.
		var modTime time.Time
		if fi, err := os.Stat(taskPath); err == nil {
			modTime = fi.ModTime()
		} else {
			modTime = time.Now()
		}

		task, changed, err := migrateTaskJSON(raw, modTime)
		if err != nil {
			logger.Store.Warn("skipping task", "name", entry.Name(), "error", err)
			continue
		}
		if task.Kind == routineKind {
			routines++
			continue
		}

		// Persist migrated task back to disk so future loads skip migration.
		if changed {
			if err := b.SaveTask(&task); err != nil {
				logger.Store.Warn("failed to persist migrated task", "name", entry.Name(), "error", err)
			}
		}

		tasks = append(tasks, &task)
	}
	if routines > 0 {
		logger.Store.Warn("routine cards are no longer read; their files stay on disk",
			"count", routines, "dir", b.dir)
	}
	return tasks, nil
}

// routineKind is the kind a stored routine card carries. Wallfacer has no
// routines: LoadAll leaves these records on disk unread and unrewritten, so a
// schedule template never loads as an ordinary backlog task.
const routineKind TaskKind = "routine"

// SaveTask atomically writes a task's metadata to its task.json file.
func (b *FilesystemBackend) SaveTask(t *Task) error {
	path := filepath.Join(b.dir, t.ID.String(), "task.json")
	return atomicfile.WriteJSON(path, t, 0644)
}

// RemoveTask permanently removes a task's directory and all its data.
func (b *FilesystemBackend) RemoveTask(taskID uuid.UUID) error {
	taskDir := filepath.Join(b.dir, taskID.String())
	return os.RemoveAll(taskDir)
}

// SaveEvent writes a single event to the task's traces directory.
func (b *FilesystemBackend) SaveEvent(taskID uuid.UUID, seq int, event TaskEvent) error {
	tracesDir := filepath.Join(b.dir, taskID.String(), "traces")
	if err := os.MkdirAll(tracesDir, 0755); err != nil {
		return err
	}
	path := filepath.Join(tracesDir, fmt.Sprintf("%04d.json", seq))
	return atomicfile.WriteJSON(path, event, 0644)
}

// LoadEvents reads all events for a task from compact.ndjson and individual
// trace files. Returns the sorted events and the highest sequence number.
func (b *FilesystemBackend) LoadEvents(taskID uuid.UUID) ([]TaskEvent, int64, error) {
	dirName := taskID.String()
	tracesDir := filepath.Join(b.dir, dirName, "traces")
	traceEntries, err := os.ReadDir(tracesDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, 0, nil
		}
		return nil, 0, err
	}

	// Phase 1: Read the compact file which contains events from previous sessions.
	compactPath := filepath.Join(tracesDir, "compact.ndjson")
	events, err := ndjson.ReadFile[TaskEvent](compactPath,
		ndjson.WithBufferSize(64*1024, 1024*1024),
		ndjson.WithOnError(func(lineNum int, err error) {
			logger.Store.Warn("skipping compact trace line", "task", dirName, "trace", "compact.ndjson", "line", lineNum, "error", err)
		}),
	)
	if err != nil {
		return nil, 0, err
	}

	// Determine the highest event ID already in the compact file so we
	// can skip numbered trace files that are already covered.
	compactMaxID := int64(0)
	for _, evt := range events {
		compactMaxID = max(compactMaxID, evt.ID)
	}

	// Phase 2: Merge in numbered trace files whose sequence exceeds the compact
	// boundary. These are events written after the last compaction.
	maxSeq := compactMaxID
	for _, te := range traceEntries {
		if te.IsDir() {
			continue
		}
		traceFile, ok := parseNumberedTraceFile(te.Name())
		if !ok || int64(traceFile.seq) <= compactMaxID {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(tracesDir, te.Name()))
		if err != nil {
			logger.Store.Warn("skipping trace", "task", dirName, "trace", te.Name(), "error", err)
			continue
		}
		var evt TaskEvent
		if err := json.Unmarshal(raw, &evt, jsonopt.Read); err != nil {
			logger.Store.Warn("skipping trace", "task", dirName, "trace", te.Name(), "error", err)
			continue
		}
		events = append(events, evt)
		if int64(traceFile.seq) > maxSeq {
			maxSeq = int64(traceFile.seq)
		}
	}

	// Sort events by ID for consistent ordering.
	slices.SortFunc(events, func(a, b TaskEvent) int {
		return cmp.Compare(a.ID, b.ID)
	})

	return events, maxSeq, nil
}

// CompactEvents writes the provided events as compact.ndjson and removes
// all numbered trace files whose sequence number is ≤ the highest event ID.
func (b *FilesystemBackend) CompactEvents(taskID uuid.UUID, events []TaskEvent) error {
	tracesDir := filepath.Join(b.dir, taskID.String(), "traces")
	dirEntries, err := os.ReadDir(tracesDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	// Determine the highest event ID — this is the compaction boundary.
	var maxID int64
	for _, evt := range events {
		maxID = max(maxID, evt.ID)
	}

	// Build compact.ndjson from the provided events.
	var compact []byte
	for _, evt := range events {
		line, err := json.Marshal(evt, jsonopt.Write)
		if err != nil {
			logger.Store.Warn("compact: skipping unmarshalable event", "task", taskID, "event_id", evt.ID, "error", err)
			continue
		}
		compact = append(compact, line...)
		compact = append(compact, '\n')
	}

	compactPath := filepath.Join(tracesDir, "compact.ndjson")
	if err := atomicfile.Write(compactPath, compact, 0644); err != nil {
		return err
	}

	// Remove individual trace files that are now covered by the compact file.
	for _, entry := range dirEntries {
		if entry.IsDir() {
			continue
		}
		traceFile, ok := parseNumberedTraceFile(entry.Name())
		if !ok {
			continue
		}
		if int64(traceFile.seq) > maxID {
			continue // beyond the compaction boundary
		}
		if err := os.Remove(filepath.Join(tracesDir, entry.Name())); err != nil && !os.IsNotExist(err) {
			logger.Store.Warn("compact: failed to remove trace", "task", taskID, "trace", entry.Name(), "error", err)
		}
	}
	return nil
}

// SaveBlob writes arbitrary named data under the task's directory.
// Parent directories are created as needed (e.g., for key "outputs/turn-0001.json").
func (b *FilesystemBackend) SaveBlob(taskID uuid.UUID, key string, data []byte) error {
	path := filepath.Join(b.dir, taskID.String(), key)
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
	}
	return atomicfile.Write(path, data, 0644)
}

// ReadBlob reads named data from the task's directory.
func (b *FilesystemBackend) ReadBlob(taskID uuid.UUID, key string) ([]byte, error) {
	path := filepath.Join(b.dir, taskID.String(), key)
	return os.ReadFile(path)
}

// DeleteBlob removes named data from the task's directory.
func (b *FilesystemBackend) DeleteBlob(taskID uuid.UUID, key string) error {
	path := filepath.Join(b.dir, taskID.String(), key)
	return os.Remove(path)
}

// ListBlobs returns the keys of all blobs for a task that start with prefix.
// Keys are returned relative to the task directory (e.g., "outputs/turn-0001.json").
// A prefix ending in "/" lists all files in that subdirectory.
func (b *FilesystemBackend) ListBlobs(taskID uuid.UUID, prefix string) ([]string, error) {
	// Split prefix into directory and filename prefix parts so we can
	// ReadDir on the parent and filter by name prefix. Examples:
	//   "outputs/turn-" → dir="outputs", filePrefix="turn-"
	//   "outputs/"      → dir="outputs", filePrefix="" (list all)
	var dirPart, filePrefix string
	if before, ok := strings.CutSuffix(prefix, "/"); ok {
		dirPart = before
		filePrefix = ""
	} else {
		dirPart = filepath.Dir(prefix)
		filePrefix = filepath.Base(prefix)
	}

	dir := filepath.Join(b.dir, taskID.String(), dirPart)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	var keys []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if filePrefix != "" && !strings.HasPrefix(name, filePrefix) {
			continue
		}
		key := filepath.Join(dirPart, name)
		keys = append(keys, key)
	}
	return keys, nil
}

// ListBlobOwners returns the UUIDs of all tasks that have the given blob key.
func (b *FilesystemBackend) ListBlobOwners(key string) ([]uuid.UUID, error) {
	entries, err := os.ReadDir(b.dir)
	if err != nil {
		return nil, err
	}

	var owners []uuid.UUID
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		id, err := uuid.Parse(entry.Name())
		if err != nil {
			continue
		}
		blobPath := filepath.Join(b.dir, entry.Name(), key)
		if _, err := os.Stat(blobPath); err == nil {
			owners = append(owners, id)
		}
	}
	return owners, nil
}
