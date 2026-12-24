// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

// errDiskFull is what a brittleBackend returns once it fails.
var errDiskFull = errors.New("disk full")

// brittleBackend is a filesystem backend whose writes can be made to fail, so
// a test can check what a handler answers when the store cannot persist.
type brittleBackend struct {
	*store.FilesystemBackend

	mu        sync.Mutex
	savesLeft int // task saves that still succeed; negative means all of them
	blobReads bool
	events    bool
}

// failSavesAfter lets n more task saves succeed and fails every later one.
func (b *brittleBackend) failSavesAfter(n int) {
	b.mu.Lock()
	b.savesLeft = n
	b.mu.Unlock()
}

// failBlobReads makes blob reads and listings fail with something other than "not found".
func (b *brittleBackend) failBlobReads() {
	b.mu.Lock()
	b.blobReads = true
	b.mu.Unlock()
}

// failEvents makes event writes fail.
func (b *brittleBackend) failEvents() {
	b.mu.Lock()
	b.events = true
	b.mu.Unlock()
}

func (b *brittleBackend) SaveTask(t *store.Task) error {
	b.mu.Lock()
	fail := b.savesLeft == 0
	if b.savesLeft > 0 {
		b.savesLeft--
	}
	b.mu.Unlock()
	if fail {
		return errDiskFull
	}
	return b.FilesystemBackend.SaveTask(t)
}

func (b *brittleBackend) ReadBlob(id uuid.UUID, key string) ([]byte, error) {
	if b.isSet(&b.blobReads) {
		return nil, errDiskFull
	}
	return b.FilesystemBackend.ReadBlob(id, key)
}

func (b *brittleBackend) ListBlobOwners(key string) ([]uuid.UUID, error) {
	if b.isSet(&b.blobReads) {
		return nil, errDiskFull
	}
	return b.FilesystemBackend.ListBlobOwners(key)
}

func (b *brittleBackend) SaveEvent(id uuid.UUID, seq int, ev store.TaskEvent) error {
	if b.isSet(&b.events) {
		return errDiskFull
	}
	return b.FilesystemBackend.SaveEvent(id, seq, ev)
}

func (b *brittleBackend) isSet(flag *bool) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return *flag
}

// stubRunner is a MockRunner with the results the error paths depend on. It
// never starts an agent.
type stubRunner struct {
	*runner.MockRunner

	commitErr      error
	ensureErr      error
	ensurePaths    map[string]string
	manifestErr    error
	containers     []executor.ContainerInfo
	circuitOpen    bool
	runPrompts     sync.Map // task ID -> prompt
	runSessions    sync.Map // task ID -> session ID
	syncedSessions sync.Map // task ID -> session ID
}

func newStubRunner() *stubRunner { return &stubRunner{MockRunner: &runner.MockRunner{}} }

func (r *stubRunner) RunBackground(id uuid.UUID, prompt, sessionID string, resumed bool) {
	r.runPrompts.Store(id, prompt)
	r.runSessions.Store(id, sessionID)
	r.MockRunner.RunBackground(id, prompt, sessionID, resumed)
}

func (r *stubRunner) SyncWorktreesBackground(id uuid.UUID, sessionID string, _ store.TaskStatus, onDone ...func()) {
	r.syncedSessions.Store(id, sessionID)
	for _, fn := range onDone {
		fn()
	}
}

func (r *stubRunner) Commit(id uuid.UUID, sessionID string) error {
	_ = r.MockRunner.Commit(id, sessionID)
	return r.commitErr
}

func (r *stubRunner) EnsureTaskWorktrees(id uuid.UUID, existing map[string]string, branch string) (map[string]string, string, error) {
	if r.ensureErr != nil {
		return nil, "", r.ensureErr
	}
	if r.ensurePaths != nil {
		return r.ensurePaths, branch, nil
	}
	return r.MockRunner.EnsureTaskWorktrees(id, existing, branch)
}

func (r *stubRunner) GenerateBoardManifest(ctx context.Context, id uuid.UUID, mount bool) (*runner.BoardManifest, error) {
	if r.manifestErr != nil {
		return nil, r.manifestErr
	}
	return r.MockRunner.GenerateBoardManifest(ctx, id, mount)
}

func (r *stubRunner) ListContainers() ([]executor.ContainerInfo, error) { return r.containers, nil }

func (r *stubRunner) ContainerCircuitAllow() bool { return !r.circuitOpen }

// newStubHandler builds a Handler over a store whose writes can be made to
// fail and a runner that starts nothing.
func newStubHandler(t *testing.T, r *stubRunner) (*Handler, *store.Store, *brittleBackend) {
	t.Helper()
	fs, err := store.NewFilesystemBackend(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	b := &brittleBackend{FilesystemBackend: fs, savesLeft: -1}
	s, err := storetest.NewStore(t, b)
	if err != nil {
		t.Fatal(err)
	}
	if r.EnvFilePath == "" {
		r.EnvFilePath = filepath.Join(t.TempDir(), ".env")
		if err := os.WriteFile(r.EnvFilePath, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return NewHandler(s, r, t.TempDir(), nil, nil), s, b
}

// seedTaskIn creates a task and forces it into the given status. A non-empty
// session is stored on it.
func seedTaskIn(t *testing.T, s *store.Store, status store.TaskStatus, session string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "add a parser", Timeout: 5})
	if err != nil {
		t.Fatal(err)
	}
	if session != "" {
		if err := s.UpdateTaskResult(ctx, task.ID, "parser added", session, "end_turn", 1); err != nil {
			t.Fatal(err)
		}
	}
	if status != store.TaskStatusBacklog {
		if err := s.ForceUpdateTaskStatus(ctx, task.ID, status); err != nil {
			t.Fatal(err)
		}
	}
	return task.ID
}

// mustTask reads a task that has to exist.
func mustTask(t *testing.T, s *store.Store, id uuid.UUID) *store.Task {
	t.Helper()
	task, err := s.GetTask(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return task
}

// hasEventText reports whether an event of the given type contains text.
func hasEventText(t *testing.T, s *store.Store, id uuid.UUID, typ store.EventType, text string) bool {
	t.Helper()
	events, err := s.GetEvents(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	for _, ev := range events {
		if ev.EventType == typ && strings.Contains(string(ev.Data), text) {
			return true
		}
	}
	return false
}

// idCall adapts a handler that takes the task ID as an argument.
func idCall(fn func(http.ResponseWriter, *http.Request, uuid.UUID), id uuid.UUID) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { fn(w, r, id) }
}

// taskMethod is a handler method that takes the task ID as an argument.
type taskMethod = func(*Handler, http.ResponseWriter, *http.Request, uuid.UUID)

// onTask binds a taskMethod to a handler and a task.
func onTask(fn taskMethod, h *Handler, id uuid.UUID) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { fn(h, w, r, id) }
}

// serve calls fn with a request that has the body and, when id is not empty,
// the {id} path value.
func serve(fn http.HandlerFunc, method, target, body, id string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if id != "" {
		req.SetPathValue("id", id)
	}
	rec := httptest.NewRecorder()
	fn(rec, req)
	return rec
}

// wantReply checks the status code and that the body contains text.
func wantReply(t *testing.T, rec *httptest.ResponseRecorder, code int, text string) {
	t.Helper()
	if rec.Code != code {
		t.Fatalf("status = %d, want %d (body %s)", rec.Code, code, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), text) {
		t.Fatalf("body = %q, want it to contain %q", rec.Body, text)
	}
}

// decodeReply decodes a JSON response body.
func decodeReply[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v, jsonopt.Read); err != nil {
		t.Fatalf("decode %q: %v", rec.Body, err)
	}
	return v
}
