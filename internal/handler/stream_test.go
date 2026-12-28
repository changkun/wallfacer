// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/runner/runnertest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

// TestStreamLogs_StoredTurns sends the stored turns of the phase that was asked
// for, without empty ones and without other files.
func TestStreamLogs_StoredTurns(t *testing.T) {
	t.Parallel()
	f := newDispatchFixture(t)
	id := uuid.MustParse(seedTask(t, f.store, store.TaskStatusDone))
	outputs := filepath.Join(f.store.DataDir(), id.String(), "outputs")
	if err := os.MkdirAll(outputs, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"turn-0001.json":       "one",
		"turn-0002.json":       "two",
		"turn-0003.json":       "",
		"turn-0003.stderr.txt": "three",
		"turn-0004.json":       " \n ",
		"turn-0005.log":        "another file",
		"metadata.json":        "another file",
	} {
		if err := os.WriteFile(filepath.Join(outputs, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(f.store.UpdateTaskTurns(t.Context(), id, 2), f.store.UpdateTaskTestRun(t.Context(), id, true, "")); err != nil {
		t.Fatal(err)
	}
	logs := func(w http.ResponseWriter, r *http.Request) { f.h.StreamLogs(w, r, id) }
	for _, tc := range []struct{ target, want string }{
		{"/logs", "one\ntwo\nthree\n"},
		{"/logs?phase=impl", "one\ntwo\n"},
		{"/logs?phase=test", "three\n"},
		{"/logs?after=1", "two\nthree\n"},
		{"/logs?after=1&phase=test", "three\n"},
		{"/logs?after=5", "(no output saved for this task)\n"},
		{"/logs?last=1000", "one\ntwo\nthree\n"},
	} {
		if got := callRoute(t, logs, http.MethodGet, tc.target, "").Body.String(); got != tc.want {
			t.Errorf("%s = %q, want %q", tc.target, got, tc.want)
		}
	}
}

// TestStreamLogs_TheEnd sends the last lines of the output and says that others were before
// them. A line is never cut, as long as there is another one.
func TestStreamLogs_TheEnd(t *testing.T) {
	t.Parallel()
	f := newDispatchFixture(t)
	id := uuid.MustParse(seedTask(t, f.store, store.TaskStatusDone))
	outputs := filepath.Join(f.store.DataDir(), id.String(), "outputs")
	if err := os.MkdirAll(outputs, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"turn-0001.json": "line 1\nline 2",
		"turn-0002.json": "line 3\nline 4\nline 5",
	} {
		if err := os.WriteFile(filepath.Join(outputs, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	logs := func(w http.ResponseWriter, r *http.Request) { f.h.StreamLogs(w, r, id) }
	const leftOut = `{"type":"system","subtype":"earlier_left_out"}` + "\n"
	for _, tc := range []struct{ last, want string }{
		{"3", leftOut + "e 5\n"},
		{"12", leftOut + "line 5\n"},
		{"13", leftOut + "line 4\nline 5\n"},
		{"20", leftOut + "line 3\nline 4\nline 5\n"},
		{"27", leftOut + "line 2\nline 3\nline 4\nline 5\n"},
		{"100", "line 1\nline 2\nline 3\nline 4\nline 5\n"},
	} {
		if got := callRoute(t, logs, http.MethodGet, "/logs?last="+tc.last, "").Body.String(); got != tc.want {
			t.Errorf("last=%s: %q, want %q", tc.last, got, tc.want)
		}
	}
	for _, wrong := range []string{"after=-1", "after=x", "last=-1", "last=x"} {
		wantResponse(t, callRoute(t, logs, http.MethodGet, "/logs?"+wrong, ""), http.StatusBadRequest, "task_log_query_invalid")
	}
}

// TestStreamLogs_UnreadableOutput reports output that cannot be listed.
func TestStreamLogs_UnreadableOutput(t *testing.T) {
	t.Parallel()
	f := newDispatchFixture(t)
	id := uuid.MustParse(seedTask(t, f.store, store.TaskStatusDone))
	replaceWithFile(t, filepath.Join(f.store.DataDir(), id.String(), "outputs"))
	logs := func(w http.ResponseWriter, r *http.Request) { f.h.StreamLogs(w, r, id) }
	for _, target := range []string{"/logs", "/logs?format=events"} {
		wantResponse(t, callRoute(t, logs, http.MethodGet, target, ""), http.StatusInternalServerError, "task_log_unreadable")
	}
}

// flushRecorder wraps httptest.ResponseRecorder and implements http.Flusher.
type flushRecorder struct {
	*httptest.ResponseRecorder
}

func (f *flushRecorder) Flush() {}

// nonFlushingWriter wraps httptest.ResponseRecorder but deliberately does NOT
// expose http.Flusher so tests can exercise the "streaming not supported" path.
type nonFlushingWriter struct {
	header http.Header
	code   int
	body   strings.Builder
}

func newNonFlushingWriter() *nonFlushingWriter {
	return &nonFlushingWriter{header: make(http.Header), code: http.StatusOK}
}

func (w *nonFlushingWriter) Header() http.Header         { return w.header }
func (w *nonFlushingWriter) WriteHeader(code int)        { w.code = code }
func (w *nonFlushingWriter) Write(b []byte) (int, error) { return w.body.Write(b) }
func (w *nonFlushingWriter) Body() string                { return w.body.String() }

// --- Additional StreamLogs coverage tests ---

// newTestHandlerWithMockRunner creates a Handler backed by a temp-dir store and
// a MockRunner (not a real Runner), so individual fields can be
// configured per-test.
func newTestHandlerWithMockRunner(t *testing.T, mock *runnertest.MockRunner) (*Board, *store.Store) {
	t.Helper()
	// t.TempDir registers its removal first, so it runs after the compaction
	// wait below (cleanups run last-in first-out), and it fails the test if
	// the directory cannot be removed rather than leaving it under TMPDIR.
	storeDir := t.TempDir()
	s, err := storetest.NewFileStore(t, storeDir)
	if err != nil {
		t.Fatal(err)
	}
	// Wait for any background compaction before the store dir is removed.
	t.Cleanup(s.WaitCompaction)

	h := newHandler(t, s, mock, t.TempDir(), nil, nil)
	// What the handler does in the background writes events after the status that
	// a test waits for.
	t.Cleanup(h.background.Wait)
	return h, s
}

// TestStreamLogs_UnknownTask verifies that StreamLogs returns 404 for unknown task IDs.
func TestStreamLogs_UnknownTask(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+uuid.New().String()+"/logs", nil)
	w := httptest.NewRecorder()
	h.StreamLogs(w, req, uuid.New())
	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404 for unknown task, got %d", w.Code)
	}
}

// TestStreamLogs_PhaseImplQueryParam sends all turns with ?phase=impl
// when the task was never tested.
func TestStreamLogs_PhaseImplQueryParam(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "impl phase test"})
	_ = h.store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusDone)

	outputsDir := filepath.Join(h.store.DataDir(), task.ID.String(), "outputs")
	_ = os.MkdirAll(outputsDir, 0755)

	_ = os.WriteFile(filepath.Join(outputsDir, "turn-0001.json"), []byte(`{"turn":1}`), 0644)

	_ = os.WriteFile(filepath.Join(outputsDir, "turn-0002.json"), []byte(`{"turn":2}`), 0644)

	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/logs?phase=impl", nil)
	w := httptest.NewRecorder()
	h.StreamLogs(w, req, task.ID)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for impl phase with turn files, got %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, `"turn":1`) {
		t.Error("expected turn 1 in impl phase output")
	}
	if !strings.Contains(body, `"turn":2`) {
		t.Error("expected turn 2 in impl phase output")
	}
}

// TestStreamLogs_PhaseTestQueryParam sends all turns with ?phase=test
// when no turn is known as the start of the test.
func TestStreamLogs_PhaseTestQueryParam(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test phase test"})
	_ = h.store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusDone)

	outputsDir := filepath.Join(h.store.DataDir(), task.ID.String(), "outputs")
	_ = os.MkdirAll(outputsDir, 0755)

	_ = os.WriteFile(filepath.Join(outputsDir, "turn-0001.json"), []byte(`{"turn":1}`), 0644)

	_ = os.WriteFile(filepath.Join(outputsDir, "turn-0002.json"), []byte(`{"turn":2}`), 0644)

	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/logs?phase=test", nil)
	w := httptest.NewRecorder()
	h.StreamLogs(w, req, task.ID)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for test phase with turn files, got %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, `"turn":1`) {
		t.Error("expected turn 1 in test phase output (fromTurn=0 means no lower bound)")
	}
	if !strings.Contains(body, `"turn":2`) {
		t.Error("expected turn 2 in test phase output")
	}
}

// TestStreamLogs_InProgress_NoFlusher refuses the live output of a running task
// over a connection that cannot send it piece by piece.
func TestStreamLogs_InProgress_NoFlusher(t *testing.T) {
	t.Parallel()
	task := newRunningTask(t, harness.Claude, "")
	w := newNonFlushingWriter()
	task.logs(w, httptest.NewRequest(http.MethodGet, "/api/tasks/x/logs", nil))
	if w.code != http.StatusInternalServerError || !strings.Contains(w.Body(), `"code":"streaming_unsupported"`) {
		t.Errorf("answer = %d %q, want 500 streaming_unsupported", w.code, w.Body())
	}
}

// TestStreamLogs_InProgress_NoLiveReader_ServesStoredLogs verifies that an
// in-progress task with no live log reader serves stored turn output.
func TestStreamLogs_InProgress_NoLiveReader_ServesStoredLogs(t *testing.T) {
	t.Parallel()
	mock := &runnertest.MockRunner{}
	h, s := newTestHandlerWithMockRunner(t, mock)

	ctx := context.Background()
	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "stored logs while in progress"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}

	// Write a stored turn file; the MockRunner has no live log reader.
	outputsDir := filepath.Join(s.DataDir(), task.ID.String(), "outputs")
	if err := os.MkdirAll(outputsDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outputsDir, "turn-0001.json"), []byte(`{"result":"stored ok"}`), 0644); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/logs", nil)
	w := &flushRecorder{ResponseRecorder: httptest.NewRecorder()}
	h.StreamLogs(w, req, task.ID)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 (stored logs), got %d: %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "stored ok") {
		t.Errorf("expected stored turn output in response, got: %s", w.Body.String())
	}
}

// TestStreamLogs_Committing_ServesStoredLogs verifies that a task in the
// "committing" status is treated as non-running and falls back to stored logs.
func TestStreamLogs_Committing_ServesStoredLogs(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "committing test"})
	_ = h.store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusCommitting)

	outputsDir := filepath.Join(h.store.DataDir(), task.ID.String(), "outputs")
	_ = os.MkdirAll(outputsDir, 0755)

	_ = os.WriteFile(filepath.Join(outputsDir, "turn-0001.json"), []byte(`{"status":"committing"}`), 0644)

	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/logs", nil)
	w := httptest.NewRecorder()
	h.StreamLogs(w, req, task.ID)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for committing task with logs, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "committing") {
		t.Errorf("expected stored log content in response, got: %s", w.Body.String())
	}
}
