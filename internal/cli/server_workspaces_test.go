// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/workspace"
)

// A server serves more than one workspace in its lifetime: the one it starts
// on and every one the user opens later. The tests below hold the later ones
// to the same treatment as the first.

const workspaceTestSpec = "specs/local/feature.md"

const workspaceTestSpecBody = `---
title: Feature
status: validated
depends_on: []
affects: []
effort: small
created: 2026-01-01
updated: 2026-01-01
author: test
dispatched_task_id: null
---

# Feature

Body.
`

// workspaceServer is a server that starts without a workspace.
type workspaceServer struct {
	t       *testing.T
	dataDir string
	manager *workspace.Manager
}

func newWorkspaceServer(t *testing.T) *workspaceServer {
	t.Helper()
	configDir := t.TempDir()
	envFile := filepath.Join(configDir, ".env")
	if err := os.WriteFile(envFile, []byte("# empty\n"), 0o600); err != nil {
		t.Fatalf("write env file: %v", err)
	}
	dataDir := filepath.Join(configDir, "data")
	sc := startServer(t, configDir, ServerConfig{
		LogFormat: "text", Addr: "127.0.0.1:0", DataDir: dataDir, EnvFile: envFile,
	}, testFS(t), testFS(t))
	t.Cleanup(sc.Shutdown)
	return &workspaceServer{t: t, dataDir: dataDir, manager: sc.Runner.WorkspaceManager()}
}

// folder returns a new workspace folder that holds one validated spec.
func (s *workspaceServer) folder() string {
	s.t.Helper()
	dir := s.t.TempDir()
	path := filepath.Join(dir, workspaceTestSpec)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(workspaceTestSpecBody), 0o600); err != nil {
		s.t.Fatal(err)
	}
	return dir
}

func (s *workspaceServer) open(folder string) *store.Store {
	s.t.Helper()
	snap, err := s.manager.Switch([]string{folder})
	if err != nil {
		s.t.Fatalf("open workspace: %v", err)
	}
	s.t.Cleanup(snap.Store.WaitCompaction)
	return snap.Store
}

// task creates a task dispatched from the folder's spec, in the given status.
func (s *workspaceServer) task(st *store.Store, status store.TaskStatus) *store.Task {
	s.t.Helper()
	task, err := st.CreateTaskWithOptions(s.t.Context(), store.TaskCreateOptions{
		Prompt: "build it", Timeout: 5, SpecSourcePath: workspaceTestSpec,
	})
	if err != nil {
		s.t.Fatalf("create task: %v", err)
	}
	if err := st.ForceUpdateTaskStatus(s.t.Context(), task.ID, status); err != nil {
		s.t.Fatalf("set status: %v", err)
	}
	return task
}

func (s *workspaceServer) waitForSpecStatus(folder string, want spec.Status) {
	s.t.Helper()
	var got spec.Status
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		parsed, err := spec.ParseFile(filepath.Join(folder, workspaceTestSpec))
		if err != nil {
			continue // the hook may be writing the file
		}
		if got = parsed.Status; got == want {
			return
		}
	}
	s.t.Fatalf("spec status = %q, want %q", got, want)
}

func TestServer_SpecCompletesInAWorkspaceOpenedLater(t *testing.T) {
	s := newWorkspaceServer(t)
	folder := s.folder()

	s.task(s.open(folder), store.TaskStatusDone)

	s.waitForSpecStatus(folder, spec.StatusComplete)
}

func TestServer_SpecCompletesWhileAnotherWorkspaceIsShown(t *testing.T) {
	s := newWorkspaceServer(t)
	working, shown := s.folder(), s.folder()
	st := s.open(working)
	task := s.task(st, store.TaskStatusInProgress)

	s.open(shown)
	if err := st.ForceUpdateTaskStatus(t.Context(), task.ID, store.TaskStatusDone); err != nil {
		t.Fatal(err)
	}

	s.waitForSpecStatus(working, spec.StatusComplete)
	s.waitForSpecStatus(shown, spec.StatusValidated)
}

// A crash leaves a running task marked in_progress in whichever workspace it
// belongs to, and nothing but recovery moves it on.
func TestServer_RecoversInterruptedTasksInAWorkspaceOpenedLater(t *testing.T) {
	s := newWorkspaceServer(t)
	folder := s.folder()
	st := s.open(folder)
	dir := s.manager.Snapshot().ScopedDataDir
	task := s.task(st, store.TaskStatusBacklog)
	s.open(s.folder()) // closes the first store, as nothing in it is active

	crashed, err := storetest.NewFileStore(t, dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := crashed.ForceUpdateTaskStatus(t.Context(), task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	crashed.Close()

	got, err := s.open(folder).GetTask(t.Context(), task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != store.TaskStatusWaiting {
		t.Fatalf("status = %q, want %q", got.Status, store.TaskStatusWaiting)
	}
}
