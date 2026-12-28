// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// TestAreDependenciesSatisfied_NoDependencies verifies that a task with no
// dependencies is always satisfied.
func TestAreDependenciesSatisfied_NoDependencies(t *testing.T) {
	s := newTestStore(t)
	task, err := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "task"})
	if err != nil {
		t.Fatal(err)
	}
	ok, err := s.AreDependenciesSatisfied(bg(), task.ID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Error("expected satisfied (no deps), got false")
	}
}

// TestAreDependenciesSatisfied_AllDone verifies that all-done dependencies
// are reported as satisfied.
func TestAreDependenciesSatisfied_AllDone(t *testing.T) {
	s := newTestStore(t)
	a, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "a"})
	b, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "b"})
	c, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "c"})
	_ = s.ForceUpdateTaskStatus(bg(), a.ID, TaskStatusDone)
	_ = s.ForceUpdateTaskStatus(bg(), b.ID, TaskStatusDone)
	_ = s.UpdateTaskDependsOn(bg(), c.ID, []string{a.ID.String(), b.ID.String()})

	ok, err := s.AreDependenciesSatisfied(bg(), c.ID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Error("expected satisfied (all deps done), got false")
	}
}

// TestAreDependenciesSatisfied_OneNotDone verifies that one incomplete
// dependency makes the result unsatisfied.
func TestAreDependenciesSatisfied_OneNotDone(t *testing.T) {
	s := newTestStore(t)
	a, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "a"})
	b, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "b"})
	c, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "c"})
	_ = s.ForceUpdateTaskStatus(bg(), a.ID, TaskStatusDone)
	_ = s.UpdateTaskStatus(bg(), b.ID, TaskStatusInProgress)
	_ = s.UpdateTaskDependsOn(bg(), c.ID, []string{a.ID.String(), b.ID.String()})

	ok, err := s.AreDependenciesSatisfied(bg(), c.ID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Error("expected unsatisfied (one dep in_progress), got true")
	}
}

// TestAreDependenciesSatisfied_DeletedDep verifies that when a dependency is
// deleted, it is removed from the dependent's DependsOn list so the dependent
// is no longer permanently blocked. After deletion, B has no remaining deps and
// AreDependenciesSatisfied reports true.
func TestAreDependenciesSatisfied_DeletedDep(t *testing.T) {
	s := newTestStore(t)
	a, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "a"})
	b, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "b"})
	_ = s.UpdateTaskDependsOn(bg(), b.ID, []string{a.ID.String()})
	_ = s.DeleteTask(bg(), a.ID, "")

	// After deletion the orphaned dependency cleanup removes A from B.DependsOn.
	bTask, err := s.GetTask(bg(), b.ID)
	if err != nil {
		t.Fatalf("GetTask B: %v", err)
	}
	if len(bTask.DependsOn) != 0 {
		t.Errorf("expected B.DependsOn empty after A deleted, got %v", bTask.DependsOn)
	}

	ok, err := s.AreDependenciesSatisfied(bg(), b.ID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Error("expected satisfied (dep deleted and cleaned up), got false")
	}
}

// TestAreDependenciesSatisfied_ArchivedDone verifies that an archived done
// task is treated as satisfied.
func TestAreDependenciesSatisfied_ArchivedDone(t *testing.T) {
	s := newTestStore(t)
	a, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "a"})
	b, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "b"})
	_ = s.ForceUpdateTaskStatus(bg(), a.ID, TaskStatusDone)
	_ = s.SetTaskArchived(bg(), a.ID, true)
	_ = s.UpdateTaskDependsOn(bg(), b.ID, []string{a.ID.String()})

	ok, err := s.AreDependenciesSatisfied(bg(), b.ID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Error("expected satisfied (dep is archived done), got false")
	}
}

// TestAreDependenciesSatisfied_TaskNotFound verifies that a non-existent task
// returns an error.
func TestAreDependenciesSatisfied_TaskNotFound(t *testing.T) {
	s := newTestStore(t)
	_, err := s.AreDependenciesSatisfied(bg(), [16]byte{0x01})
	if err == nil {
		t.Error("expected error for non-existent task, got nil")
	}
}

// TestUpdateTaskDependsOn_Persists verifies that depends_on is written to disk
// and reloaded correctly.
func TestUpdateTaskDependsOn_Persists(t *testing.T) {
	s := newTestStore(t)
	a, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "a"})
	b, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "b"})
	_ = s.UpdateTaskDependsOn(bg(), b.ID, []string{a.ID.String()})

	// Reload from the same directory.
	s2, err := newTestFileStore(t, s.dir)
	if err != nil {
		t.Fatalf("NewStore reload: %v", err)
	}
	task, err := s2.GetTask(bg(), b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(task.DependsOn) != 1 || task.DependsOn[0] != a.ID.String() {
		t.Errorf("expected DependsOn=[%s], got %v", a.ID, task.DependsOn)
	}
}

// TestUpdateTaskDependsOn_ClearsToNil verifies that setting an empty slice
// stores nil (omitempty) so the JSON field is absent.
func TestUpdateTaskDependsOn_ClearsToNil(t *testing.T) {
	s := newTestStore(t)
	a, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "a"})
	b, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "b"})
	_ = s.UpdateTaskDependsOn(bg(), b.ID, []string{a.ID.String()})
	_ = s.UpdateTaskDependsOn(bg(), b.ID, []string{}) // clear

	// Reload from disk to check persisted JSON.
	s2, err := newTestFileStore(t, s.dir)
	if err != nil {
		t.Fatalf("NewStore reload: %v", err)
	}
	task, err := s2.GetTask(bg(), b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(task.DependsOn) != 0 {
		t.Errorf("expected DependsOn nil after clear, got %v", task.DependsOn)
	}

	// Also verify the raw JSON does not contain the key (omitempty).
	taskFile := filepath.Join(s.dir, b.ID.String(), "task.json")
	raw, err := os.ReadFile(taskFile)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m, jsonopt.Read); err != nil {
		t.Fatal(err)
	}
	if _, present := m["depends_on"]; present {
		t.Error("expected depends_on absent from JSON after clear (omitempty), but key was found")
	}
}

func TestAreDependenciesSatisfied_MalformedUUID(t *testing.T) {
	s := newTestStore(t)
	task, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{
		Prompt:    "deps",
		DependsOn: []string{"not-a-uuid"},
	})

	sat, err := s.AreDependenciesSatisfied(bg(), task.ID)
	if err != nil {
		t.Fatalf("AreDependenciesSatisfied: %v", err)
	}
	if sat {
		t.Error("expected unsatisfied for malformed UUID dependency")
	}
}

func TestAreDependenciesSatisfied_UnknownDep(t *testing.T) {
	s := newTestStore(t)
	dep, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "dep"})
	task, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{
		Prompt:    "main",
		DependsOn: []string{dep.ID.String()},
	})

	// Directly remove the dep from s.tasks (bypassing removeOrphanedDependents).
	s.mu.Lock()
	delete(s.tasks, dep.ID)
	s.mu.Unlock()

	sat, err := s.AreDependenciesSatisfied(bg(), task.ID)
	if err != nil {
		t.Fatalf("AreDependenciesSatisfied: %v", err)
	}
	if sat {
		t.Error("expected unsatisfied when the dependency does not exist")
	}
}

func TestDeleteTask_RemovesOrphanedDepsMultiple(t *testing.T) {
	s := newTestStore(t)
	parent, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "parent"})
	child1, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "c1", DependsOn: []string{parent.ID.String()}})
	child2, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "c2", DependsOn: []string{parent.ID.String()}})
	s.DeleteTask(bg(), parent.ID, "cleanup") //nolint:errcheck
	got1, _ := s.GetTask(bg(), child1.ID)
	got2, _ := s.GetTask(bg(), child2.ID)
	if len(got1.DependsOn) != 0 || len(got2.DependsOn) != 0 {
		t.Error("children should have empty DependsOn after parent delete")
	}
}
