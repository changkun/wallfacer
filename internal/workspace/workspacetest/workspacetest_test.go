// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workspacetest_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/testenv"
	"latere.ai/x/wallfacer/internal/workspace"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

func TestMain(m *testing.M) { os.Exit(testenv.RunIsolated(m)) }

// open returns the tasks of a workspace, which stays open until the test ends.
func open(t *testing.T, m *workspace.Manager, id string) *store.Store {
	t.Helper()
	opened, release, err := m.Open(id)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	return opened.Store
}

// A second manager on the same folder has the workspaces and the tasks of the first.
func TestManager_GoesOnWhereTheFirstHasEnded(t *testing.T) {
	configDir := t.TempDir()
	first := workspacetest.Manager(t, configDir)
	made, err := first.Create("", []string{t.TempDir()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	task, err := open(t, first, made.ID).CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "p"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := open(t, workspacetest.Manager(t, configDir), made.ID).GetTask(t.Context(), task.ID); err != nil {
		t.Error(err)
	}
}

func newStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := storetest.NewFileStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestOne_HasTheTasksOfTheStore(t *testing.T) {
	tasks := newStore(t)
	if got := open(t, workspacetest.One(t, t.TempDir(), tasks, t.TempDir()), workspacetest.ID); got != tasks {
		t.Error("the workspace has a store of its own")
	}
}

// stopped is a test that ends as soon as something fails.
type stopped struct {
	testing.TB
	failed bool
}

func (s *stopped) Helper() {}
func (s *stopped) Fatal(...any) {
	s.failed = true
	runtime.Goexit()
}

// A test does not go on with a list of workspaces that was not written.
func TestOne_EndsTheTestWithoutAList(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	tasks := newStore(t)
	s, end := &stopped{TB: t}, make(chan struct{})
	go func() {
		defer close(end)
		workspacetest.One(s, file, tasks)
	}()
	<-end
	if !s.failed {
		t.Error("the test went on")
	}
}
