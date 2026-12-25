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
	"slices"
	"strings"
	"sync"
	"testing"

	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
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

func TestGetConfig_AlwaysIncludesCodexSandbox(t *testing.T) {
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
	raw, ok := resp["sandboxes"].([]any)
	if !ok {
		t.Fatalf("expected sandboxes array, got %T (%v)", resp["sandboxes"], resp["sandboxes"])
	}
	sandboxes := make([]string, 0, len(raw))
	for _, v := range raw {
		if s, ok := v.(string); ok {
			sandboxes = append(sandboxes, s)
		}
	}
	if !slices.Contains(sandboxes, "claude") {
		t.Fatalf("expected sandboxes to include claude, got %v", sandboxes)
	}
	if !slices.Contains(sandboxes, "codex") {
		t.Fatalf("expected sandboxes to include codex, got %v", sandboxes)
	}
	// Every registered harness reaches the UI; cursor is registered.
	if !slices.Contains(sandboxes, "cursor") {
		t.Fatalf("expected sandboxes to include cursor, got %v", sandboxes)
	}
	if !slices.Contains(sandboxes, "opencode") {
		t.Fatalf("expected sandboxes to include opencode, got %v", sandboxes)
	}
	if !slices.Contains(sandboxes, "pi") {
		t.Fatalf("expected sandboxes to include pi, got %v", sandboxes)
	}
}

// TestAvailableSandboxes_IncludesRegisteredHarnesses asserts the built-in
// sandbox list is driven by the harness registry, so a registered harness
// (cursor) appears without being hardcoded.
func TestAvailableSandboxes_IncludesRegisteredHarnesses(t *testing.T) {
	t.Parallel()
	got := availableSandboxes(envconfig.Config{})
	for _, want := range []harness.ID{harness.Claude, harness.Codex, harness.Cursor, harness.OpenCode, harness.Pi} {
		if !slices.Contains(got, want) {
			t.Errorf("availableSandboxes missing %q: %v", want, got)
		}
	}
}

// TestGetConfig_CursorUsableByDefault asserts cursor is reported usable in
// the GetConfig response (it has no codex-style key gate in v1).
func TestGetConfig_CursorUsableByDefault(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithEnv(t)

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
	usable, ok := resp["sandbox_usable"].(map[string]any)
	if !ok {
		t.Fatalf("expected sandbox_usable object, got %T (%v)", resp["sandbox_usable"], resp["sandbox_usable"])
	}
	if usable["cursor"] != true {
		t.Fatalf("expected sandbox_usable.cursor=true, got %v", usable["cursor"])
	}
}

// TestGetConfig_Toolless checks that the settings can say whose agents have no tool at all.
func TestGetConfig_Toolless(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithEnv(t)
	w := httptest.NewRecorder()
	h.GetConfig(w, httptest.NewRequest(http.MethodGet, "/api/config", nil))
	var resp configResponse
	if err := json.UnmarshalRead(w.Body, &resp, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if want := []harness.ID{harness.Claude, harness.Pi, harness.Topos}; !slices.Equal(resp.Toolless, want) {
		t.Errorf("without tools are %v, want %v", resp.Toolless, want)
	}
}

// TestGetConfig_OpenCodeUsableByDefault asserts opencode is reported usable in
// the GetConfig response. opencode manages provider auth itself, so it has no
// codex-style key gate.
func TestGetConfig_OpenCodeUsableByDefault(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithEnv(t)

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
	usable, ok := resp["sandbox_usable"].(map[string]any)
	if !ok {
		t.Fatalf("expected sandbox_usable object, got %T (%v)", resp["sandbox_usable"], resp["sandbox_usable"])
	}
	if usable["opencode"] != true {
		t.Fatalf("expected sandbox_usable.opencode=true, got %v", usable["opencode"])
	}
}

func TestGetConfig_ReportsCodexUnavailableWhenUntested(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithEnv(t)
	reqEnv := httptest.NewRequest(http.MethodPut, "/api/env", strings.NewReader(`{"openai_api_key":"sk-test"}`))
	wEnv := httptest.NewRecorder()
	h.UpdateEnvConfig(wEnv, reqEnv)
	if wEnv.Code != http.StatusNoContent {
		t.Fatalf("expected env update 204, got %d: %s", wEnv.Code, wEnv.Body.String())
	}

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
	usable, ok := resp["sandbox_usable"].(map[string]any)
	if !ok {
		t.Fatalf("expected sandbox_usable object, got %T (%v)", resp["sandbox_usable"], resp["sandbox_usable"])
	}
	if codex, ok := usable["codex"].(bool); !ok || codex {
		t.Fatalf("expected sandbox_usable.codex=false before test, got %v", usable["codex"])
	}
}

func TestGetConfig_ReportsCodexUsableWithHostAuth(t *testing.T) {
	t.Parallel()
	h, _, _ := newTestHandlerWithEnvAndCodexAuth(t)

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
	usable, ok := resp["sandbox_usable"].(map[string]any)
	if !ok {
		t.Fatalf("expected sandbox_usable object, got %T (%v)", resp["sandbox_usable"], resp["sandbox_usable"])
	}
	if codex, ok := usable["codex"].(bool); !ok || !codex {
		t.Fatalf("expected sandbox_usable.codex=true with host auth + passed test, got %v", usable["codex"])
	}
}

func TestGetConfig_SandboxActivities(t *testing.T) {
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

	raw, ok := resp["sandbox_activities"].([]any)
	if !ok {
		t.Fatalf("expected sandbox_activities to be an array, got %T (%v)", resp["sandbox_activities"], resp["sandbox_activities"])
	}

	// Must contain at least the seven canonical entries.
	want := store.SandboxActivities
	if len(raw) < len(want) {
		t.Fatalf("expected at least %d sandbox_activities, got %d: %v", len(want), len(raw), raw)
	}

	got := make([]string, 0, len(raw))
	for _, v := range raw {
		s, ok := v.(string)
		if !ok {
			t.Fatalf("sandbox_activities entry is not a string: %T (%v)", v, v)
		}
		got = append(got, s)
	}

	// Value must exactly equal store.SandboxActivities.
	for i, key := range want {
		if !slices.Contains(got, string(key)) {
			t.Errorf("sandbox_activities[%d] = %q not found in response %v", i, key, got)
		}
	}
	if len(got) != len(want) {
		t.Errorf("expected sandbox_activities length %d, got %d: %v", len(want), len(got), got)
	}
}

// --- UpdateAutomation ---

func TestUpdateAutomation_InvalidJSON(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	req := httptest.NewRequest(http.MethodPut, "/automation", strings.NewReader("{bad"))
	w := httptest.NewRecorder()
	h.UpdateAutomation(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestUpdateAutomation_EnableAutoimplement(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	if h.AutoimplementEnabled() {
		t.Fatal("autoimplement should be off initially")
	}

	body := `{"autoimplement": true}`
	req := httptest.NewRequest(http.MethodPut, "/automation", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.UpdateAutomation(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]any
	_ = json.UnmarshalRead(w.Body, &resp, jsonopt.Read)

	if enabled, ok := resp["autoimplement"].(bool); !ok || !enabled {
		t.Errorf("expected autoimplement=true in response, got %v", resp["autoimplement"])
	}
	if !h.AutoimplementEnabled() {
		t.Error("expected autoimplement to be enabled after update")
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

func TestGetFiles_ListsWorkspaceFiles(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)

	// Create some files in the workspace.
	_ = os.WriteFile(filepath.Join(ws, "main.go"), []byte("package main"), 0644)

	_ = os.WriteFile(filepath.Join(ws, "README.md"), []byte("# readme"), 0644)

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
	if len(files) < 2 {
		t.Errorf("expected at least 2 files, got %d: %v", len(files), files)
	}

	// Files should be prefixed with the workspace basename.
	base := filepath.Base(ws)
	for _, f := range files {
		if !strings.HasPrefix(f.(string), base+"/") {
			t.Errorf("file path %q should be prefixed with %q", f, base+"/")
		}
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

func TestGitStatus_WithWorkspace(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	h, _ := newTestHandlerWithWorkspacesFromRepo(t, repo)
	req := httptest.NewRequest(http.MethodGet, "/api/git/status", nil)
	w := httptest.NewRecorder()
	h.GitStatus(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
}

// --- isAllowedWorkspace ---

func TestHasFolder_AllowsConfigured(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)
	if !h.hasFolder(ws) {
		t.Errorf("expected %q to be allowed workspace", ws)
	}
}

func TestHasFolder_RejectsUnknown(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	if h.hasFolder("/tmp/not-a-workspace") {
		t.Error("expected /tmp/not-a-workspace to be rejected")
	}
}

// --- GitPush (error cases) ---

func TestGitPush_InvalidJSON(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	req := httptest.NewRequest(http.MethodPost, "/api/git/push", strings.NewReader("{bad"))
	w := httptest.NewRecorder()
	h.GitPush(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for invalid JSON, got %d", w.Code)
	}
}

func TestGitPush_RejectsUnknownWorkspace(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	body := `{"workspace": "/tmp/not-configured"}`
	req := httptest.NewRequest(http.MethodPost, "/api/git/push", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.GitPush(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for unknown workspace, got %d", w.Code)
	}
}

// --- GitBranches ---

func TestGitBranches_MissingWorkspace(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	req := httptest.NewRequest(http.MethodGet, "/api/git/branches", nil)
	w := httptest.NewRecorder()
	h.GitBranches(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for missing workspace param, got %d", w.Code)
	}
}

func TestGitBranches_UnknownWorkspace(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	req := httptest.NewRequest(http.MethodGet, "/api/git/branches?workspace=/unknown", nil)
	w := httptest.NewRecorder()
	h.GitBranches(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for unknown workspace, got %d", w.Code)
	}
}

func TestGitBranches_ValidRepo(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	h, _ := newTestHandlerWithWorkspacesFromRepo(t, repo)
	req := httptest.NewRequest(http.MethodGet, "/api/git/branches?workspace="+repo, nil)
	w := httptest.NewRecorder()
	h.GitBranches(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var resp map[string]any
	_ = json.UnmarshalRead(w.Body, &resp, jsonopt.Read)

	if _, ok := resp["branches"]; !ok {
		t.Error("expected branches in response")
	}
	if _, ok := resp["current"]; !ok {
		t.Error("expected current in response")
	}
}

// --- GitCheckout (validation) ---

func TestGitCheckout_InvalidJSON(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	req := httptest.NewRequest(http.MethodPost, "/api/git/checkout", strings.NewReader("{bad"))
	w := httptest.NewRecorder()
	h.GitCheckout(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for invalid JSON, got %d", w.Code)
	}
}

func TestGitCheckout_RejectsUnknownWorkspace(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	body := `{"workspace": "/not/configured", "branch": "main"}`
	req := httptest.NewRequest(http.MethodPost, "/api/git/checkout", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.GitCheckout(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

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
	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test", Timeout: 15})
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

func TestGitCreateBranch_InvalidJSON(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	req := httptest.NewRequest(http.MethodPost, "/api/git/create-branch", strings.NewReader("{bad"))
	w := httptest.NewRecorder()
	h.GitCreateBranch(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for invalid JSON, got %d", w.Code)
	}
}

func TestGitCreateBranch_RejectsUnknownWorkspace(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	body := `{"workspace": "/not/configured", "branch": "new-branch"}`
	req := httptest.NewRequest(http.MethodPost, "/api/git/create-branch", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.GitCreateBranch(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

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

	task, _ := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test", Timeout: 15})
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

// --- GitSyncWorkspace ---

func TestGitSyncWorkspace_InvalidJSON(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	req := httptest.NewRequest(http.MethodPost, "/api/git/sync", strings.NewReader("{bad"))
	w := httptest.NewRecorder()
	h.GitSyncWorkspace(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for invalid JSON, got %d", w.Code)
	}
}

func TestGitSyncWorkspace_RejectsUnknownWorkspace(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	body := `{"workspace": "/not/configured"}`
	req := httptest.NewRequest(http.MethodPost, "/api/git/sync", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.GitSyncWorkspace(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

// --- GitRebaseOnMain ---

func TestGitRebaseOnMain_InvalidJSON(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	req := httptest.NewRequest(http.MethodPost, "/api/git/rebase", strings.NewReader("{bad"))
	w := httptest.NewRecorder()
	h.GitRebaseOnMain(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for invalid JSON, got %d", w.Code)
	}
}

func TestGitRebaseOnMain_RejectsUnknownWorkspace(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	body := `{"workspace": "/not/configured"}`
	req := httptest.NewRequest(http.MethodPost, "/api/git/rebase", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.GitRebaseOnMain(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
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

// --- strict JSON decoding ---

// TestUpdateAutomation_RejectsUnknownFields verifies that unknown JSON keys return 400.
func TestUpdateAutomation_RejectsUnknownFields(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	body := `{"autotest": true, "unknown_field": "surprise"}`
	req := httptest.NewRequest(http.MethodPut, "/automation", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.UpdateAutomation(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for unknown fields, got %d: %s", w.Code, w.Body.String())
	}
}

// TestUpdateAutomation_RejectsTrailingContent verifies that trailing data after
// the JSON object returns 400.
func TestUpdateAutomation_RejectsTrailingContent(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithWorkspaces(t)
	body := `{"autotest": true} trailing`
	req := httptest.NewRequest(http.MethodPut, "/automation", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.UpdateAutomation(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for trailing content, got %d: %s", w.Code, w.Body.String())
	}
}

// TestConfig_DefaultHarnessIsTheOneThatRuns checks that the console is told the
// harness that a task without one of its own is given to.
func TestConfig_DefaultHarnessIsTheOneThatRuns(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		env  string
		want harness.ID
	}{
		"no setting":               {"", harness.Claude},
		"a model of Codex":         {"CODEX_DEFAULT_MODEL=codex-mini-latest\n", harness.Claude},
		"a default":                {"WALLFACER_DEFAULT_SANDBOX=codex\n", harness.Codex},
		"one for the work on code": {"WALLFACER_DEFAULT_SANDBOX=claude\nWALLFACER_SANDBOX_IMPLEMENTATION=codex\n", harness.Codex},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h, _ := newTestHandlerWithWorkspaces(t)
			if err := os.WriteFile(h.envFile, []byte(tc.env), 0o600); err != nil {
				t.Fatal(err)
			}
			if got := h.serverSettings().DefaultSandbox; got != tc.want {
				t.Errorf("default harness = %s, want %s", got, tc.want)
			}
		})
	}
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
	if err := os.WriteFile(envPath, []byte("WALLFACER_PLANNING_WINDOW_DAYS=14\n"), 0600); err != nil {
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
