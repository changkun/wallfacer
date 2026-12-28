// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"context"
	"encoding/json/jsontext"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/logger"
)

// levelCaptureHandler records the levels and messages of emitted slog records
// so tests can assert on log severity.
type levelCaptureHandler struct {
	records []slog.Record
}

func (h *levelCaptureHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h *levelCaptureHandler) Handle(_ context.Context, r slog.Record) error {
	h.records = append(h.records, r)
	return nil
}
func (h *levelCaptureHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h *levelCaptureHandler) WithGroup(string) slog.Handler      { return h }

func (h *levelCaptureHandler) countAtLevel(level slog.Level) int {
	n := 0
	for _, r := range h.records {
		if r.Level == level {
			n++
		}
	}
	return n
}

// newTestBackend creates a FilesystemBackend rooted in a fresh temporary directory.
func newTestBackend(t *testing.T) *FilesystemBackend {
	t.Helper()
	b, err := NewFilesystemBackend(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestFilesystemBackend_Init(t *testing.T) {
	b := newTestBackend(t)
	id := uuid.New()

	if err := b.Init(id); err != nil {
		t.Fatalf("Init: %v", err)
	}

	// Verify task dir and traces subdir exist.
	tracesDir := filepath.Join(b.dir, id.String(), "traces")
	if fi, err := os.Stat(tracesDir); err != nil {
		t.Fatalf("traces dir not created: %v", err)
	} else if !fi.IsDir() {
		t.Fatal("traces path is not a directory")
	}
}

// TestFilesystemBackend_LoadAll_SkipsOrphanDirQuietly pins the fix for noisy
// load warnings: a UUID directory without task.json (an incomplete task, e.g.
// Init ran before SaveTask) must be skipped without a WARN, while a task.json
// that exists but cannot be parsed still warns. Valid tasks load regardless.
func TestFilesystemBackend_LoadAll_SkipsOrphanDirQuietly(t *testing.T) {
	b := newTestBackend(t)

	// Valid task.
	valid := &Task{
		ID:        uuid.New(),
		Prompt:    "valid",
		Status:    TaskStatusBacklog,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	if err := b.Init(valid.ID); err != nil {
		t.Fatal(err)
	}
	if err := b.SaveTask(valid); err != nil {
		t.Fatal(err)
	}

	// Orphan: UUID dir with no task.json (mirrors the reported warnings).
	orphan := uuid.New()
	if err := b.Init(orphan); err != nil {
		t.Fatal(err)
	}

	// Corrupt: UUID dir with an unparseable task.json.
	corrupt := uuid.New()
	if err := os.MkdirAll(filepath.Join(b.dir, corrupt.String()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(b.dir, corrupt.String(), "task.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}

	capture := &levelCaptureHandler{}
	orig := logger.Store
	logger.Store = slog.New(capture)
	t.Cleanup(func() { logger.Store = orig })

	tasks, unread, err := b.LoadAll()
	if err != nil {
		t.Fatalf("LoadAll: %v", err)
	}
	if len(tasks) != 1 || tasks[0].ID != valid.ID {
		t.Fatalf("expected only the valid task, got %d tasks", len(tasks))
	}

	// The orphan is not missed; the corrupt task is.
	if want := []string{filepath.Join(b.dir, corrupt.String())}; !slices.Equal(unread, want) {
		t.Errorf("unread = %q, want %q", unread, want)
	}
	if got := capture.countAtLevel(slog.LevelError); got != 1 {
		t.Errorf("expected exactly 1 ERROR (the corrupt task), got %d", got)
	}
	if got := capture.countAtLevel(slog.LevelDebug); got != 1 {
		t.Errorf("expected exactly 1 DEBUG (the orphan dir), got %d", got)
	}
}

func TestFilesystemBackend_BlobRoundTrip(t *testing.T) {
	b := newTestBackend(t)
	id := uuid.New()
	if err := b.Init(id); err != nil {
		t.Fatal(err)
	}

	key := "oversight.json"
	data := []byte(`{"status":"complete"}`)

	if err := b.SaveBlob(id, key, data); err != nil {
		t.Fatalf("SaveBlob: %v", err)
	}

	got, err := b.ReadBlob(id, key)
	if err != nil {
		t.Fatalf("ReadBlob: %v", err)
	}
	if string(got) != string(data) {
		t.Errorf("ReadBlob = %q, want %q", got, data)
	}

	if err := b.DeleteBlob(id, key); err != nil {
		t.Fatalf("DeleteBlob: %v", err)
	}

	_, err = b.ReadBlob(id, key)
	if !os.IsNotExist(err) {
		t.Errorf("ReadBlob after delete: got err=%v, want os.ErrNotExist", err)
	}
}

func TestFilesystemBackend_ListBlobs(t *testing.T) {
	b := newTestBackend(t)
	id := uuid.New()
	if err := b.Init(id); err != nil {
		t.Fatal(err)
	}

	// Write some output blobs.
	for _, key := range []string{
		"outputs/turn-0001.json",
		"outputs/turn-0001.stderr.txt",
		"outputs/turn-0002.json",
		"oversight.json",
	} {
		if err := b.SaveBlob(id, key, []byte("data")); err != nil {
			t.Fatal(err)
		}
	}

	// List with prefix "outputs/turn-" should return 3 keys.
	keys, err := b.ListBlobs(id, "outputs/turn-")
	if err != nil {
		t.Fatalf("ListBlobs: %v", err)
	}
	if len(keys) != 3 {
		t.Errorf("got %d keys, want 3: %v", len(keys), keys)
	}

	// List with prefix "outputs/" should return all 3 output files.
	keys, err = b.ListBlobs(id, "outputs/")
	if err != nil {
		t.Fatalf("ListBlobs (all outputs): %v", err)
	}
	if len(keys) != 3 {
		t.Errorf("got %d keys, want 3: %v", len(keys), keys)
	}

	// List missing directory should return nil, nil.
	keys, err = b.ListBlobs(id, "nonexistent/")
	if err != nil {
		t.Fatalf("ListBlobs (missing dir): %v", err)
	}
	if len(keys) != 0 {
		t.Errorf("expected 0 keys for missing dir, got %d", len(keys))
	}
}

func TestFilesystemBackend_ListBlobOwners(t *testing.T) {
	b := newTestBackend(t)
	id1, id2, id3 := uuid.New(), uuid.New(), uuid.New()

	for _, id := range []uuid.UUID{id1, id2, id3} {
		if err := b.Init(id); err != nil {
			t.Fatal(err)
		}
	}

	// Only id1 and id3 get a tombstone.json blob.
	if err := b.SaveBlob(id1, "tombstone.json", []byte("{}")); err != nil {
		t.Fatal(err)
	}
	if err := b.SaveBlob(id3, "tombstone.json", []byte("{}")); err != nil {
		t.Fatal(err)
	}

	owners, err := b.ListBlobOwners("tombstone.json")
	if err != nil {
		t.Fatalf("ListBlobOwners: %v", err)
	}
	if len(owners) != 2 {
		t.Fatalf("got %d owners, want 2", len(owners))
	}

	ownerSet := map[uuid.UUID]bool{}
	for _, o := range owners {
		ownerSet[o] = true
	}
	if !ownerSet[id1] || !ownerSet[id3] {
		t.Errorf("owners = %v, want {%s, %s}", owners, id1, id3)
	}
	if ownerSet[id2] {
		t.Errorf("id2 should not be an owner")
	}
}

func TestFilesystemBackend_LoadEvents_MissingTask(t *testing.T) {
	b := newTestBackend(t)
	id := uuid.New()

	// Task directory doesn't exist — should return empty, no error.
	events, maxSeq, err := b.LoadEvents(id)
	if err != nil {
		t.Fatalf("LoadEvents (missing task): %v", err)
	}
	if len(events) != 0 || maxSeq != 0 {
		t.Errorf("got %d events, maxSeq=%d; want 0, 0", len(events), maxSeq)
	}
}

func TestSaveEvent_CreatesTracesDir(t *testing.T) {
	dir := t.TempDir()
	backend, _ := NewFilesystemBackend(dir)
	taskID := uuid.New()
	// Don't Init — let SaveEvent create the traces dir.
	evt := TaskEvent{ID: 1, EventType: EventTypeOutput, Data: jsontext.Value(`{}`), CreatedAt: time.Now()}
	if err := backend.SaveEvent(taskID, 1, evt); err != nil {
		t.Fatalf("SaveEvent: %v", err)
	}
}

func TestListBlobOwners_SkipsNonUUIDAndFiles(t *testing.T) {
	dir := t.TempDir()
	backend, _ := NewFilesystemBackend(dir)
	os.MkdirAll(filepath.Join(dir, "not-a-uuid"), 0755)                           //nolint:errcheck
	os.WriteFile(filepath.Join(dir, "not-a-uuid", "test.txt"), []byte("x"), 0644) //nolint:errcheck
	os.WriteFile(filepath.Join(dir, "stray-file.txt"), []byte("x"), 0644)         //nolint:errcheck
	id := uuid.New()
	os.MkdirAll(filepath.Join(dir, id.String()), 0755)                           //nolint:errcheck
	os.WriteFile(filepath.Join(dir, id.String(), "test.txt"), []byte("x"), 0644) //nolint:errcheck
	os.MkdirAll(filepath.Join(dir, uuid.New().String()), 0755)                   //nolint:errcheck
	owners, _ := backend.ListBlobOwners("test.txt")
	if len(owners) != 1 {
		t.Errorf("expected 1 owner, got %d", len(owners))
	}
}

func TestCompactEvents_NonExistentDir(t *testing.T) {
	dir := t.TempDir()
	backend, _ := NewFilesystemBackend(dir)
	if err := backend.CompactEvents(uuid.New(), nil); err != nil {
		t.Fatalf("expected nil, got: %v", err)
	}
}
