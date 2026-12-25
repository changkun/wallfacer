// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"bytes"
	"encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"latere.ai/x/pkg/metrics"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/runner/runnertest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
)

// newWorkspaceTestServer boots an in-process HTTP server on the workspaces of
// configDir, whose tasks are in its folder data, so workspace CRUD and what is in
// a workspace can be driven end to end over the mux→handler→manager→store path.
// The MockRunner's Cmd is "true", so created tasks stay in backlog and never run;
// no agent or trace compaction is involved.
func newWorkspaceTestServer(t *testing.T, configDir string) *httptest.Server {
	t.Helper()
	envPath := filepath.Join(configDir, ".env")
	if err := os.WriteFile(envPath, []byte("ANTHROPIC_API_KEY=test\n"), 0o600); err != nil {
		t.Fatalf("write env file: %v", err)
	}
	mgr := workspace.NewManager(workspace.Config{ConfigDir: configDir, DataDir: filepath.Join(configDir, "data"), OpenStore: store.NewFileStore})
	mock := &runnertest.MockRunner{EnvFilePath: envPath}
	h := newHandler(t, mgr, mock, configDir)
	mux := New(h, calendar.NewBook(t.TempDir())).Routes(metrics.NewRegistry(), IndexViewData{}, testFS(t), nil)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func wsReq(t *testing.T, method, url, body string) *http.Response {
	t.Helper()
	var rdr io.Reader
	if body != "" {
		rdr = bytes.NewBufferString(body)
	}
	req, err := http.NewRequest(method, url, rdr)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	return resp
}

// mustJSON marshals v to a JSON string through the encoder rather than string
// concatenation. Request/fixture bodies embed t.TempDir() paths, and a Windows
// temp path (e.g. C:\Users\...) pasted raw into a JSON literal produces an
// invalid "\U..." escape that fails to parse. Marshaling escapes it correctly.
func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v, jsonopt.Write)
	if err != nil {
		t.Fatalf("marshal json: %v", err)
	}
	return string(b)
}

func decodeWS(t *testing.T, resp *http.Response) map[string]any {
	t.Helper()
	defer func() { _ = resp.Body.Close() }()
	var m map[string]any
	if err := json.UnmarshalRead(resp.Body, &m, jsonopt.Read); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return m
}

// countTasks counts the tasks of the workspace with this address.
func countTasks(t *testing.T, address string) int {
	t.Helper()
	resp, err := http.Get(address + "/tasks")
	if err != nil {
		t.Fatalf("GET tasks: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	var tasks []store.Task
	if err := json.UnmarshalRead(resp.Body, &tasks, jsonopt.Read); err != nil {
		t.Fatalf("decode tasks: %v", err)
	}
	return len(tasks)
}

// TestWorkspaceLifecycleE2E drives the whole workspace model over real HTTP and
// proves the two properties that justify it: a task created in a workspace
// SURVIVES a folder edit (identity decoupled from membership), and a second
// workspace over the same folders has INDEPENDENT, empty history.
func TestWorkspaceLifecycleE2E(t *testing.T) {
	srv := newWorkspaceTestServer(t, t.TempDir())
	dirA, dirB := t.TempDir(), t.TempDir()
	create := func(name string, folders ...string) (id, address string) {
		made := decodeWS(t, wsReq(t, http.MethodPost, srv.URL+"/api/workspaces", mustJSON(t, map[string]any{"name": name, "folders": folders})))
		id, _ = made["id"].(string)
		if id == "" {
			t.Fatalf("create %s returned no id: %v", name, made)
		}
		return id, srv.URL + "/api/o/local/w/" + id
	}

	idA, a := create("A", dirA)
	resp := postJSON(t, a+"/tasks", `{"prompt":"work in A"}`)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create task: status %d", resp.StatusCode)
	}
	if n := countTasks(t, a); n != 1 {
		t.Fatalf("expected 1 task in A, got %d", n)
	}

	// Edit A's folders (add dirB). The task must survive.
	editResp := wsReq(t, http.MethodPut, srv.URL+"/api/workspaces/"+idA,
		mustJSON(t, map[string]any{"folders": []string{dirA, dirB}}))
	_ = editResp.Body.Close()
	if editResp.StatusCode != http.StatusOK {
		t.Fatalf("edit folders: status %d", editResp.StatusCode)
	}
	if n := countTasks(t, a); n != 1 {
		t.Fatalf("task lost after folder edit: got %d tasks, want 1 (history orphaned)", n)
	}
	edited, _ := decodeWS(t, wsReq(t, http.MethodGet, a, ""))["workspace"].(map[string]any)
	if folders, _ := edited["folders"].([]any); edited["id"] != idA || len(folders) != 2 {
		t.Fatalf("after the edit the workspace is %v, want %s with two folders", edited, idA)
	}

	// Workspace B over the SAME folder has an empty board, and A keeps its own.
	idB, b := create("B", dirA)
	if idB == idA {
		t.Fatalf("create B returned the id of A")
	}
	if n := countTasks(t, b); n != 0 {
		t.Fatalf("workspace B over the same folder inherited history: got %d tasks, want 0", n)
	}
	if n := countTasks(t, a); n != 1 {
		t.Fatalf("A has %d tasks once B is open, want 1", n)
	}

	for id, address := range map[string]string{idB: b, idA: a} {
		deleted := wsReq(t, http.MethodDelete, srv.URL+"/api/workspaces/"+id, "")
		_ = deleted.Body.Close()
		if deleted.StatusCode/100 != 2 {
			t.Fatalf("delete %s: status %d", id, deleted.StatusCode)
		}
		gone := wsReq(t, http.MethodGet, address+"/tasks", "")
		_ = gone.Body.Close()
		if gone.StatusCode != http.StatusNotFound {
			t.Errorf("the tasks of a deleted workspace: status %d, want 404", gone.StatusCode)
		}
	}
}

// TestWorkspaceMigrationE2E seeds a legacy workspace-groups.json plus an orphan
// data directory, runs the startup migration, then boots the manager+handler and
// lists workspaces over HTTP — proving the migration result is consumable by the
// live server (live group + adopted dormant orphan both appear).
func TestWorkspaceMigrationE2E(t *testing.T) {
	configDir := t.TempDir()
	dataDir := filepath.Join(configDir, "data")
	dirLive := t.TempDir()

	// Legacy file with one live group.
	legacy := mustJSON(t, []map[string]any{{"name": "Live", "workspaces": []string{dirLive}}})
	if err := os.WriteFile(filepath.Join(configDir, "workspace-groups.json"), []byte(legacy), 0o644); err != nil {
		t.Fatalf("write legacy: %v", err)
	}
	// An orphan data dir with task history (matches no live group).
	orphanDir := filepath.Join(dataDir, "abc0000000000099", "task-1")
	if err := os.MkdirAll(orphanDir, 0o755); err != nil {
		t.Fatalf("mkdir orphan: %v", err)
	}
	if err := os.WriteFile(filepath.Join(orphanDir, "task.json"), []byte(`{"worktree_paths":{}}`), 0o644); err != nil {
		t.Fatalf("write orphan task: %v", err)
	}

	migrated, err := workspace.MigrateToWorkspaces(configDir, dataDir, "e2e")
	if err != nil || !migrated {
		t.Fatalf("migration: migrated=%v err=%v", migrated, err)
	}

	srv := newWorkspaceTestServer(t, configDir)
	resp := decodeWS(t, wsReq(t, http.MethodGet, srv.URL+"/api/workspaces", ""))
	list, _ := resp["workspaces"].([]any)
	var live, dormant int
	for _, item := range list {
		w, _ := item.(map[string]any)
		if d, _ := w["dormant"].(bool); d {
			dormant++
		} else {
			live++
		}
	}
	if live != 1 {
		t.Errorf("expected 1 live workspace post-migration over HTTP, got %d (%v)", live, list)
	}
	if dormant != 1 {
		t.Errorf("expected 1 dormant (adopted orphan) workspace, got %d", dormant)
	}
}
