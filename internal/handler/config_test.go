// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/workspace"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// syncResponseWriter wraps httptest.ResponseRecorder with a mutex so that
// concurrent writes (from an SSE handler goroutine) and reads (from the test
// goroutine polling for events) do not race on the underlying bytes.Buffer.
type syncResponseWriter struct {
	mu  sync.Mutex
	buf bytes.Buffer
	rec *httptest.ResponseRecorder
}

func newSyncResponseWriter() *syncResponseWriter {
	w := &syncResponseWriter{rec: httptest.NewRecorder()}
	// Replace the recorder's body so Header()/WriteHeader() still work,
	// but all Write calls go through our mutex-protected buffer.
	w.rec.Body = &w.buf
	return w
}

func (w *syncResponseWriter) Header() http.Header  { return w.rec.Header() }
func (w *syncResponseWriter) WriteHeader(code int) { w.rec.WriteHeader(code) }
func (w *syncResponseWriter) Flush()               {} // no-op; satisfies http.Flusher

func (w *syncResponseWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.rec.Write(p)
}

// bodyString returns the accumulated response body in a thread-safe manner.
func (w *syncResponseWriter) bodyString() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}

// newTestHandlerWithWorkspaces creates a Handler with real workspace directories
// and an env file, so config/git/files endpoints can function.
func newTestHandlerWithWorkspaces(t *testing.T) (*Board, string) {
	t.Helper()
	ws := t.TempDir()
	configDir := t.TempDir()

	// storetest.NewFileStore registers s.Close so background trace compaction
	// is drained before t.TempDir's RemoveAll runs (a terminal-state
	// transition would otherwise race the cleanup with "directory not empty").
	s, err := storetest.NewFileStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	envPath := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(envPath, []byte{}, 0644); err != nil {
		t.Fatal(err)
	}

	r := runner.NewRunner(s, runner.RunnerConfig{
		EnvFile:      envPath,
		Workspaces:   []string{ws},
		WorktreesDir: t.TempDir(),
	})
	t.Cleanup(r.Shutdown)
	h := newHandler(t, s, r, configDir, []string{ws}, nil)
	return h, ws
}

// --- GetConfig ---

func TestAutomationSwitches_OffByDefault(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	h.GetWorkspace(w, req)

	if got := decodeResponse[workspaceState](t, w).Automation; got != (automationSwitches{}) {
		t.Errorf("a new workspace has %+v, want every switch off", got)
	}
}

// --- UpdateAutomation ---

func TestUpdateAutomation_RefusedBodies(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	for name, body := range map[string]string{
		"not JSON":         `{bad`,
		"unknown field":    `{"autotest": true, "unknown_field": "surprise"}`,
		"trailing content": `{"autotest": true} trailing`,
	} {
		t.Run(name, func(t *testing.T) {
			wantResponse(t, callRoute(t, h.UpdateAutomation, http.MethodPut, "/automation", body), http.StatusBadRequest, "invalid_body")
		})
	}
}

func TestUpdateAutomation_DisableAutoimplement(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	h.SetAutoimplement(true)

	body := `{"autoimplement": false}`
	req := httptest.NewRequest(http.MethodPut, "/automation", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.UpdateAutomation(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if h.AutoimplementEnabled() {
		t.Error("expected autoimplement to be disabled")
	}
}

func TestUpdateAutomation_NoFieldChangesNothing(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	h.SetAutoimplement(true)

	// Empty body — should not change autoimplement.
	body := `{}`
	req := httptest.NewRequest(http.MethodPut, "/automation", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.UpdateAutomation(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if !h.AutoimplementEnabled() {
		t.Error("expected autoimplement to remain enabled when not specified in request")
	}
}

// --- GetFiles ---

func TestGetFiles_EmptyWorkspace(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	req := httptest.NewRequest(http.MethodGet, "/api/files", nil)
	w := httptest.NewRecorder()
	h.GetFiles(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var resp map[string]any
	_ = json.UnmarshalRead(w.Body, &resp, jsonopt.Read)

	files, ok := resp["files"].([]any)
	if !ok {
		t.Fatalf("expected files array, got %v", resp["files"])
	}
	if len(files) != 0 {
		t.Errorf("expected 0 files in empty workspace, got %d", len(files))
	}
}

func TestGetFiles_SkipsHiddenDirs(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)

	// Create files in a hidden dir (should be skipped).
	hiddenDir := filepath.Join(ws, ".git")
	_ = os.MkdirAll(hiddenDir, 0755)

	_ = os.WriteFile(filepath.Join(hiddenDir, "config"), []byte("git config"), 0644)

	// Create a visible file.
	_ = os.WriteFile(filepath.Join(ws, "visible.txt"), []byte("visible"), 0644)

	req := httptest.NewRequest(http.MethodGet, "/api/files", nil)
	w := httptest.NewRecorder()
	h.GetFiles(w, req)

	var resp map[string]any
	_ = json.UnmarshalRead(w.Body, &resp, jsonopt.Read)

	files, _ := resp["files"].([]any)

	for _, f := range files {
		if strings.Contains(f.(string), ".git") {
			t.Errorf("files should not include hidden directory entries, got: %s", f)
		}
	}
}

func TestGetFiles_SkipsNodeModules(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)

	nodeModules := filepath.Join(ws, "node_modules")
	_ = os.MkdirAll(nodeModules, 0755)

	_ = os.WriteFile(filepath.Join(nodeModules, "package.js"), []byte("module"), 0644)

	_ = os.WriteFile(filepath.Join(ws, "index.js"), []byte("main"), 0644)

	req := httptest.NewRequest(http.MethodGet, "/api/files", nil)
	w := httptest.NewRecorder()
	h.GetFiles(w, req)

	var resp map[string]any
	_ = json.UnmarshalRead(w.Body, &resp, jsonopt.Read)

	files, _ := resp["files"].([]any)

	for _, f := range files {
		if strings.Contains(f.(string), "node_modules") {
			t.Errorf("node_modules should be skipped, got: %s", f)
		}
	}
}

// --- GitStatus ---

func TestGitStatus_NoFolder(t *testing.T) {
	t.Parallel()
	h := newStaticWorkspaceHandler(t, nil)
	req := httptest.NewRequest(http.MethodGet, "/api/git/status", nil)
	w := httptest.NewRecorder()
	h.GitStatus(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var statuses []any
	_ = json.UnmarshalRead(w.Body, &statuses, jsonopt.Read)

	if len(statuses) != 0 {
		t.Errorf("expected 0 statuses (no folder), got %d", len(statuses))
	}
}

// --- Git routes ---

// Every git route refuses a body that it cannot read, and a folder that is not
// one of the workspace.
func TestGitRoutes_RefusedRequests(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	for name, route := range map[string]http.HandlerFunc{
		"push":           h.GitPush,
		"checkout":       h.GitCheckout,
		"create-branch":  h.GitCreateBranch,
		"sync":           h.GitSyncWorkspace,
		"rebase-on-main": h.GitRebaseOnMain,
	} {
		t.Run(name, func(t *testing.T) {
			target := "/api/git/" + name
			wantResponse(t, callRoute(t, route, http.MethodPost, target, `{bad`), http.StatusBadRequest, "invalid_body")
			wantResponse(t, callRoute(t, route, http.MethodPost, target, `{"workspace": "/not/configured"}`),
				http.StatusBadRequest, "git_folder_not_in_workspace")
		})
	}
	for _, query := range []string{"", "?workspace=/unknown"} {
		wantResponse(t, callRoute(t, h.GitBranches, http.MethodGet, "/api/git/branches"+query, ""),
			http.StatusBadRequest, "git_folder_not_in_workspace")
	}
}

// --- GitCheckout (validation) ---

func TestGitCheckout_RejectsInvalidBranchName(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	h, _ := newTestHandlerWithWorkspacesFromRepo(t, repo)

	tests := []struct {
		branch string
	}{
		{"branch with spaces"},
		{"branch..dotdot"},
		{""},
	}
	for _, tc := range tests {
		body := jsonObj("workspace", repo, "branch", tc.branch)
		req := httptest.NewRequest(http.MethodPost, "/api/git/checkout", strings.NewReader(body))
		w := httptest.NewRecorder()
		h.GitCheckout(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("expected 400 for branch %q, got %d", tc.branch, w.Code)
		}
	}
}

func TestGitCheckout_RejectsWhenTasksInProgress(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	h, _ := newTestHandlerWithWorkspacesFromRepo(t, repo)
	ctx := context.Background()

	// Create a task and move it to in_progress.
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test"})
	_ = h.store.UpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress)

	_ = h.store.UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: filepath.Join(t.TempDir(), "wt")}, "task-branch")

	body := jsonObj("workspace", repo, "branch", "main")
	req := httptest.NewRequest(http.MethodPost, "/api/git/checkout", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.GitCheckout(w, req)

	if w.Code != http.StatusConflict {
		t.Errorf("expected 409 when tasks in progress, got %d", w.Code)
	}
}

// --- GitCreateBranch (validation) ---

func TestGitCreateBranch_RejectsInvalidBranchName(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	h, _ := newTestHandlerWithWorkspacesFromRepo(t, repo)

	body := jsonObj("workspace", repo, "branch", "bad..branch")
	req := httptest.NewRequest(http.MethodPost, "/api/git/create-branch", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.GitCreateBranch(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for invalid branch name, got %d", w.Code)
	}
}

func TestGitCreateBranch_RejectsWhenTasksInProgress(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	h, _ := newTestHandlerWithWorkspacesFromRepo(t, repo)
	ctx := context.Background()

	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test"})
	_ = h.store.UpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress)

	_ = h.store.UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: filepath.Join(t.TempDir(), "wt")}, "task-branch")

	body := jsonObj("workspace", repo, "branch", "new-branch")
	req := httptest.NewRequest(http.MethodPost, "/api/git/create-branch", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.GitCreateBranch(w, req)

	if w.Code != http.StatusConflict {
		t.Errorf("expected 409 when tasks in progress, got %d", w.Code)
	}
}

// --- helpers ---

// newTestHandlerWithWorkspacesFromRepo creates a Handler configured with the
// given repo directory as its workspace.
func newTestHandlerWithWorkspacesFromRepo(t *testing.T, repo string) (*Board, string) {
	t.Helper()
	configDir := t.TempDir()
	s, err := storetest.NewFileStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := runner.NewRunner(s, runner.RunnerConfig{Workspaces: []string{repo}, WorktreesDir: t.TempDir()})
	t.Cleanup(r.Shutdown)
	return newHandler(t, s, r, configDir, []string{repo}, nil), repo
}

// newTestHandlerWithRealWorkspaceManager creates a Handler backed by a real
// workspace.Manager, which can have more workspaces than the open one.
func newTestHandlerWithRealWorkspaceManager(t *testing.T) (*Board, *workspace.Manager, string) {
	t.Helper()
	configDir := t.TempDir()

	envFile := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(envFile, []byte{}, 0o644); err != nil {
		t.Fatal(err)
	}

	folder := t.TempDir()
	wsMgr := workspacetest.Manager(t, configDir)
	ws, err := wsMgr.Create("", []string{folder}, nil)
	if err != nil {
		t.Fatal(err)
	}

	r := runner.NewRunner(nil, runner.RunnerConfig{
		EnvFile:          envFile,
		WorktreesDir:     t.TempDir(),
		WorkspaceManager: wsMgr,
	})
	return openTestBoard(t, NewHandler(wsMgr, r, configDir, nil), ws.ID), wsMgr, folder
}

func TestGetConfig_IncludesTerminalEnabled(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	req := httptest.NewRequest(http.MethodGet, "/api/config", nil)
	w := httptest.NewRecorder()
	h.GetConfig(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var resp map[string]any
	if err := json.UnmarshalRead(w.Body, &resp, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	te, ok := resp["terminal_enabled"]
	if !ok {
		t.Fatal("terminal_enabled key missing from config response")
	}
	if te.(bool) != true {
		t.Errorf("terminal_enabled = %v; want true by default", te)
	}
}

func TestConfigResponse_IncludesAgentSessionWindowDays(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	configDir := t.TempDir()

	s, err := storetest.NewFileStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	// Seed the env file with an explicit override so we can verify that
	// /api/config surfaces the parsed value (not just the default).
	envPath := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(envPath, []byte("WALLFACER_AGENT_SESSION_WINDOW_DAYS=14\n"), 0600); err != nil {
		t.Fatalf("write env: %v", err)
	}

	r := runner.NewRunner(s, runner.RunnerConfig{
		WorktreesDir: t.TempDir(),
		EnvFile:      envPath,
		Workspaces:   []string{ws},
	})
	t.Cleanup(r.Shutdown)
	h := newHandler(t, s, r, configDir, []string{ws}, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/config", nil)
	w := httptest.NewRecorder()
	h.GetConfig(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", w.Code, w.Body.String())
	}
	var resp map[string]any
	if err := json.UnmarshalRead(w.Body, &resp, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}

	got, ok := resp["agent_session_window_days"]
	if !ok {
		t.Fatal("agent_session_window_days missing from config response")
	}
	// JSON numbers decode into float64 when the target is map[string]any.
	if n, _ := got.(float64); int(n) != 14 {
		t.Errorf("agent_session_window_days = %v, want 14", got)
	}
}

func TestConfigResponse_AgentSessionWindowDaysDefault(t *testing.T) {
	t.Parallel()
	// With no env file configured (h.envFile == ""), the handler must still
	// return a sensible default so the UI always has a value to start with.
	h, _ := newTestHandlerWithWorkspacesFromRepo(t, t.TempDir())

	req := httptest.NewRequest(http.MethodGet, "/api/config", nil)
	w := httptest.NewRecorder()
	h.GetConfig(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", w.Code, w.Body.String())
	}
	var resp map[string]any
	if err := json.UnmarshalRead(w.Body, &resp, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	got, ok := resp["agent_session_window_days"]
	if !ok {
		t.Fatal("agent_session_window_days missing from config response")
	}
	if n, _ := got.(float64); int(n) != 30 {
		t.Errorf("agent_session_window_days = %v, want 30 (default)", got)
	}
}
