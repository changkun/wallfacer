// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// The names of this file are exported for the tests in package runner_test.

// LogOf stands in for the log of the package until the test ends, so the test is not
// parallel. What it returns reads the log once r has nothing more to do in the background,
// which writes to it, too.
func LogOf(t *testing.T, r *Runner) (read func() string) {
	t.Helper()
	var log bytes.Buffer
	r.backgroundWg.Wait()
	was := logger.Runner
	logger.Runner = slog.New(slog.NewTextHandler(&log, nil))
	t.Cleanup(func() {
		r.backgroundWg.Wait()
		logger.Runner = was
	})
	return func() string {
		r.backgroundWg.Wait()
		return log.String()
	}
}

// repoTemplate makes one repository with a commit on main. It lies in the home
// folder of the test process, which goes when the process ends.
var repoTemplate = sync.OnceValues(func() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, "repo-template")
	if err := os.Mkdir(dir, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("start\n"), 0o644); err != nil {
		return "", err
	}
	for _, args := range [][]string{
		// Without the sample hooks a copy is a dozen small files.
		{"init", "--template=", "-b", "main"},
		{"config", "user.name", "Test"},
		{"config", "user.email", "test@test.com"},
		{"config", "core.autocrlf", "false"},
		{"add", "."},
		{"commit", "-m", "start"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			return "", fmt.Errorf("git %v: %w\n%s", args, err, out)
		}
	}
	return dir, nil
})

// NewRepo returns a repository with one commit on main. All of them start from
// the same commit.
func NewRepo(t *testing.T) string {
	t.Helper()
	template, err := repoTemplate()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(template)); err != nil {
		t.Fatal(err)
	}
	return dir
}

// WaitUntil polls until ok holds. Its limit is only reached when something is wrong,
// and ten landings take half a minute on a busy Windows machine.
func WaitUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Minute); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("gave up waiting until %s", what)
		}
	}
}

// landWork accepts the work of a task, and waits until it has landed or a person
// has to decide, which ends in the status want.
func landWork(t *testing.T, s *store.Store, r *Runner, id uuid.UUID, want store.TaskStatus) *store.Task {
	t.Helper()
	if err := errors.Join(
		s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusWaiting),
		s.Accept(t.Context(), id, store.Acceptance{By: store.TriggerUser}),
	); err != nil {
		t.Fatal(err)
	}
	r.Land(id)
	r.backgroundWg.Wait()
	task, err := s.GetTask(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != want {
		t.Fatalf("status %s with landing %+v, want %s", task.Status, task.Landing, want)
	}
	return task
}

// CollectWorktrees collects the worktrees once, as the watcher does at each interval.
func (r *Runner) CollectWorktrees() { r.collectAllWorktrees(r.shutdownCtx) }

// RepairWorktrees repairs the worktrees of every open workspace once.
func (r *Runner) RepairWorktrees() { r.repairWorktrees(r.shutdownCtx) }
