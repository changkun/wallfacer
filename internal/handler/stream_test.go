// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/runner/runnertest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

// --- parseTurnNumber ---

func TestParseTurnNumber_ValidJSON(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		want     int
	}{
		{"simple json", "turn-0001.json", 1},
		{"zero padded", "turn-0042.json", 42},
		{"three digits", "turn-100.json", 100},
		{"stderr txt", "turn-0001.stderr.txt", 1},
		{"turn 0", "turn-0000.json", 0},
		{"large turn", "turn-9999.json", 9999},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := parseTurnNumber(tc.filename)
			if got != tc.want {
				t.Errorf("parseTurnNumber(%q) = %d, want %d", tc.filename, got, tc.want)
			}
		})
	}
}

func TestParseTurnNumber_Invalid(t *testing.T) {
	tests := []struct {
		name     string
		filename string
	}{
		{"no dot", "turn-0001"},
		{"not a turn file", "output.json"},
		{"empty string", ""},
		{"just dot", "turn-.json"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := parseTurnNumber(tc.filename)
			if got != 0 {
				t.Errorf("parseTurnNumber(%q) = %d, want 0", tc.filename, got)
			}
		})
	}
}

// --- serveStoredLogs (via StreamLogs for non-running tasks) ---

func TestServeStoredLogs_ShowsNoOutputMessage(t *testing.T) {
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test", Timeout: 15})

	// Create an empty outputs directory but no turn files.
	outputsDir := filepath.Join(h.store.DataDir(), task.ID.String(), "outputs")
	_ = os.MkdirAll(outputsDir, 0755)

	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/logs", nil)
	w := httptest.NewRecorder()
	h.serveStoredLogs(w, req, task.ID)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 (empty dir), got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "no output saved") {
		t.Errorf("expected 'no output saved' message, got: %s", w.Body.String())
	}
}

func TestServeStoredLogs_ServesTurnFiles(t *testing.T) {
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test", Timeout: 15})

	outputsDir := filepath.Join(h.store.DataDir(), task.ID.String(), "outputs")
	_ = os.MkdirAll(outputsDir, 0755)

	_ = os.WriteFile(filepath.Join(outputsDir, "turn-0001.json"), []byte(`{"result": "ok"}`), 0644)

	_ = os.WriteFile(filepath.Join(outputsDir, "turn-0002.json"), []byte(`{"result": "done"}`), 0644)

	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/logs", nil)
	w := httptest.NewRecorder()
	h.serveStoredLogs(w, req, task.ID)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, `"result": "ok"`) {
		t.Errorf("expected turn 1 output in response, got: %s", body)
	}
	if !strings.Contains(body, `"result": "done"`) {
		t.Errorf("expected turn 2 output in response, got: %s", body)
	}
}

func TestServeStoredLogsUpTo_FiltersHigherTurns(t *testing.T) {
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test", Timeout: 15})

	outputsDir := filepath.Join(h.store.DataDir(), task.ID.String(), "outputs")
	_ = os.MkdirAll(outputsDir, 0755)

	_ = os.WriteFile(filepath.Join(outputsDir, "turn-0001.json"), []byte(`{"turn": 1}`), 0644)

	_ = os.WriteFile(filepath.Join(outputsDir, "turn-0002.json"), []byte(`{"turn": 2}`), 0644)

	_ = os.WriteFile(filepath.Join(outputsDir, "turn-0003.json"), []byte(`{"turn": 3}`), 0644)

	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/logs", nil)
	w := httptest.NewRecorder()
	h.serveStoredLogsUpTo(w, req, task.ID, 2)

	body := w.Body.String()
	if !strings.Contains(body, `"turn": 1`) {
		t.Error("expected turn 1 in response")
	}
	if !strings.Contains(body, `"turn": 2`) {
		t.Error("expected turn 2 in response")
	}
	if strings.Contains(body, `"turn": 3`) {
		t.Error("turn 3 should be excluded (above maxTurn=2)")
	}
}

func TestServeStoredLogsFrom_FiltersLowerTurns(t *testing.T) {
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test", Timeout: 15})

	outputsDir := filepath.Join(h.store.DataDir(), task.ID.String(), "outputs")
	_ = os.MkdirAll(outputsDir, 0755)

	_ = os.WriteFile(filepath.Join(outputsDir, "turn-0001.json"), []byte(`{"turn": 1}`), 0644)

	_ = os.WriteFile(filepath.Join(outputsDir, "turn-0002.json"), []byte(`{"turn": 2}`), 0644)

	_ = os.WriteFile(filepath.Join(outputsDir, "turn-0003.json"), []byte(`{"turn": 3}`), 0644)

	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/logs", nil)
	w := httptest.NewRecorder()
	h.serveStoredLogsFrom(w, req, task.ID, 2)

	body := w.Body.String()
	if strings.Contains(body, `"turn": 1`) {
		t.Error("turn 1 should be excluded (at or below fromTurn=2)")
	}
	if strings.Contains(body, `"turn": 2`) {
		t.Error("turn 2 should be excluded (exclusive: fromTurn=2 means >2)")
	}
	if !strings.Contains(body, `"turn": 3`) {
		t.Error("expected turn 3 in response (above fromTurn=2)")
	}
}

func TestServeStoredLogs_SkipsEmptyFiles(t *testing.T) {
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test", Timeout: 15})

	outputsDir := filepath.Join(h.store.DataDir(), task.ID.String(), "outputs")
	_ = os.MkdirAll(outputsDir, 0755)

	// Empty file — should be skipped.
	_ = os.WriteFile(filepath.Join(outputsDir, "turn-0001.json"), []byte(""), 0644)

	_ = os.WriteFile(filepath.Join(outputsDir, "turn-0002.json"), []byte("  \n  "), 0644)

	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/logs", nil)
	w := httptest.NewRecorder()
	h.serveStoredLogs(w, req, task.ID)

	if !strings.Contains(w.Body.String(), "no output saved") {
		t.Errorf("expected 'no output saved' message for empty files, got: %s", w.Body.String())
	}
}

func TestServeStoredLogs_SkipsNonTurnFiles(t *testing.T) {
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test", Timeout: 15})

	outputsDir := filepath.Join(h.store.DataDir(), task.ID.String(), "outputs")
	_ = os.MkdirAll(outputsDir, 0755)

	// Non-turn file — should be skipped.
	_ = os.WriteFile(filepath.Join(outputsDir, "metadata.json"), []byte(`{"meta": true}`), 0644)

	_ = os.WriteFile(filepath.Join(outputsDir, "turn-0001.json"), []byte(`{"turn": 1}`), 0644)

	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/logs", nil)
	w := httptest.NewRecorder()
	h.serveStoredLogs(w, req, task.ID)

	body := w.Body.String()
	if strings.Contains(body, `"meta": true`) {
		t.Error("metadata.json should not appear in logs output")
	}
	if !strings.Contains(body, `"turn": 1`) {
		t.Error("expected turn-0001.json content in output")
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
// a MockRunner (not a real Runner), so individual fields like ContainerNameFn
// can be configured per-test.
func newTestHandlerWithMockRunner(t *testing.T, mock *runnertest.MockRunner) (*Handler, *store.Store) {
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

	h := &Handler{runner: mock, store: s}
	return h, s
}

// TestStreamLogs_UnknownTask verifies that StreamLogs returns 404 for unknown task IDs.
func TestStreamLogs_UnknownTask(t *testing.T) {
	h := newTestHandler(t)
	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+uuid.New().String()+"/logs", nil)
	w := httptest.NewRecorder()
	h.StreamLogs(w, req, uuid.New())
	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404 for unknown task, got %d", w.Code)
	}
}

// TestStreamLogs_DoneTaskServesStoredLogs verifies that StreamLogs falls back to
// serveStoredLogs for tasks that are done (no live container).
func TestStreamLogs_DoneTaskServesStoredLogs(t *testing.T) {
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test", Timeout: 15})
	_ = h.store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusDone)

	// Write a turn file so serveStoredLogs returns 200 instead of 404.
	outputsDir := filepath.Join(h.store.DataDir(), task.ID.String(), "outputs")
	_ = os.MkdirAll(outputsDir, 0755)

	_ = os.WriteFile(filepath.Join(outputsDir, "turn-0001.json"), []byte(`{"result":"ok"}`), 0644)

	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/logs", nil)
	w := httptest.NewRecorder()
	h.StreamLogs(w, req, task.ID)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for done task with logs, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), `"result":"ok"`) {
		t.Errorf("expected turn output in response, got: %s", w.Body.String())
	}
}

// TestStreamLogs_CancelledTaskServesStoredLogs verifies that StreamLogs falls
// back to serveStoredLogs for cancelled tasks.
func TestStreamLogs_CancelledTaskServesStoredLogs(t *testing.T) {
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "cancel test", Timeout: 15})
	_ = h.store.UpdateTaskStatus(ctx, task.ID, store.TaskStatusCancelled)

	// No turn files; serveStoredLogs returns 200 with "no output" message.
	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/logs", nil)
	w := httptest.NewRecorder()
	h.StreamLogs(w, req, task.ID)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200 (no logs), got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "no output saved") {
		t.Errorf("expected 'no output saved' message, got: %s", w.Body.String())
	}
}

// TestStreamLogs_PhaseImplQueryParam verifies that ?phase=impl routes to
// serveStoredLogsUpTo. With TestRunStartTurn=0 (default), maxTurn=0 means
// no upper bound and all saved turns are served.
func TestStreamLogs_PhaseImplQueryParam(t *testing.T) {
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "impl phase test", Timeout: 15})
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

// TestStreamLogs_PhaseTestQueryParam verifies that ?phase=test routes to
// serveStoredLogsFrom for non-running tasks.
func TestStreamLogs_PhaseTestQueryParam(t *testing.T) {
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test phase test", Timeout: 15})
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

// TestStreamLogs_InProgressNoContainerExitsOnContextCancel verifies that
// StreamLogs for an in-progress task with no live container (runner returns "")
// falls back gracefully (serveStoredLogs) rather than panicking.
func TestStreamLogs_InProgressNoContainerExitsOnContextCancel(t *testing.T) {
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "in progress no container", Timeout: 15})
	_ = h.store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress)

	// The mock runner always returns "" for ContainerName, so StreamLogs
	// falls back to serveStoredLogs (no turn files → 200 with message).
	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/logs", nil)
	w := httptest.NewRecorder()
	h.StreamLogs(w, req, task.ID)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200 (no logs), got %d", w.Code)
	}
}

// TestStreamLogs_InProgress_NoFlusher verifies that StreamLogs returns 500 when
// the ResponseWriter does not implement http.Flusher and the task is in-progress
// with a live container name. Uses nonFlushingWriter which deliberately omits
// the http.Flusher interface.
func TestStreamLogs_InProgress_NoFlusher(t *testing.T) {
	mock := &runnertest.MockRunner{
		Cmd:             "echo",
		ContainerNameFn: func(_ uuid.UUID) string { return "test-container" },
	}
	h, s := newTestHandlerWithMockRunner(t, mock)

	ctx := context.Background()
	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "no-flusher test", Timeout: 15})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/logs", nil)
	// nonFlushingWriter deliberately does not implement http.Flusher.
	w := newNonFlushingWriter()
	h.StreamLogs(w, req, task.ID)

	if w.code != http.StatusInternalServerError {
		t.Errorf("expected 500 (no flusher), got %d", w.code)
	}
}

// TestStreamLogs_InProgress_NoLiveReader_ServesStoredLogs verifies that an
// in-progress task with no live log reader serves stored turn output rather
// than shelling out to a container runtime. Host execution has no container
// log to stream, so the runner's Cmd (a nonexistent binary here) must never be
// exec'd — a 200 with the stored output proves the container fallback is gone.
func TestStreamLogs_InProgress_NoLiveReader_ServesStoredLogs(t *testing.T) {
	mock := &runnertest.MockRunner{
		Cmd:             "/nonexistent-binary-that-must-not-run",
		ContainerNameFn: func(_ uuid.UUID) string { return "ignored-name" },
	}
	h, s := newTestHandlerWithMockRunner(t, mock)

	ctx := context.Background()
	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "stored logs while in progress", Timeout: 15})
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

// TestStreamLogs_PhaseTest_InProgress verifies that ?phase=test for an
// in-progress task does NOT go to serveStoredLogsFrom but instead falls
// through to the live container path (or stored logs if no container).
func TestStreamLogs_PhaseTest_InProgress(t *testing.T) {
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "phase-test in-progress", Timeout: 15})
	_ = h.store.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress)

	// No container (real runner returns ""), so falls back to serveStoredLogs.
	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/logs?phase=test", nil)
	w := httptest.NewRecorder()
	h.StreamLogs(w, req, task.ID)

	// No turn files saved → serveStoredLogs → 200 with "no output" message.
	if w.Code != http.StatusOK {
		t.Errorf("expected 200 (no logs), got %d", w.Code)
	}
}

// TestStreamLogs_Committing_ServesStoredLogs verifies that a task in the
// "committing" status is treated as non-running and falls back to stored logs.
func TestStreamLogs_Committing_ServesStoredLogs(t *testing.T) {
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "committing test", Timeout: 15})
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

// TestStreamTasks_Keepalive verifies that the tasks SSE stream sends
// periodic heartbeat events to prevent the connection from going idle.
func TestStreamTasks_Keepalive(t *testing.T) {
	// Use a very short keepalive interval for the test.
	orig := constants.SSEKeepaliveInterval
	constants.SSEKeepaliveInterval = 20 * time.Millisecond
	t.Cleanup(func() { constants.SSEKeepaliveInterval = orig })

	h := newTestHandler(t)
	ctx := context.Background()
	_, _ = h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "keepalive test", Timeout: 15})

	reqCtx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, "/api/tasks/stream", nil).WithContext(reqCtx)
	w := &flushRecorder{ResponseRecorder: httptest.NewRecorder()}

	done := make(chan struct{})
	go func() {
		defer close(done)
		h.StreamTasks(w, req)
	}()

	// Wait long enough for at least one heartbeat to fire.
	time.Sleep(80 * time.Millisecond)
	cancel()
	<-done

	body := w.Body.String()
	if !strings.Contains(body, "event: heartbeat") {
		t.Errorf("expected heartbeat event in response, got:\n%s", body)
	}
}

// TestServeStoredLogsRange_DirectoryMissing verifies that serveStoredLogsRange
// returns 200 with "no output saved" when no turn files exist.
func TestServeStoredLogsRange_DirectoryMissing(t *testing.T) {
	h := newTestHandler(t)
	ctx := context.Background()
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "missing dir", Timeout: 15})

	// Do NOT create the outputs directory.
	req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+task.ID.String()+"/logs", nil)
	w := httptest.NewRecorder()
	h.serveStoredLogsRange(w, req, task.ID, 0, 0)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for missing outputs, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "no output saved") {
		t.Errorf("expected 'no output saved' message, got: %s", w.Body.String())
	}
}
