// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/workspace"
)

// gitRun executes a git command in dir and returns trimmed stdout.
// It fails the test on error.
func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s in %s failed: %v\n%s", strings.Join(args, " "), dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

// gitRunMayFail executes a git command in dir and returns stdout.
// Does not fail the test on error.
func gitRunMayFail(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// setupTestRunner creates a Store and Runner for testing.
// The agent command is a dummy since we're testing host-side operations.
func setupTestRunner(t *testing.T, workspaces []string) (*store.Store, *Runner) {
	t.Helper()
	return setupTestRunnerWithManager(t, workspaces, nil)
}

// setupTestRunnerWithManager is like setupTestRunner but accepts an optional
// workspace manager. Passing the manager at construction avoids data races
// with the board subscription goroutine that reads workspaceManager.
func setupTestRunnerWithManager(t *testing.T, workspaces []string, mgr *workspace.Manager) (*store.Store, *Runner) {
	t.Helper()
	// Use os.MkdirTemp so that late trace writes from background goroutines
	// (which race with shutdown) don't cause TempDir cleanup failures on
	// platforms that surface "directory not empty" errors (e.g. macOS).
	dataDir, err := os.MkdirTemp("", "wallfacer-runner-test-*")
	if err != nil {
		t.Fatal(err)
	}
	s, err := storetest.NewFileStore(t, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	// Cleanups run LIFO: we want Shutdown -> WaitCompaction -> Close
	// -> RemoveAll, so register in reverse order.
	t.Cleanup(func() { _ = os.RemoveAll(dataDir) })
	t.Cleanup(func() { s.Close() })
	t.Cleanup(s.WaitCompaction)

	worktreesDir := filepath.Join(t.TempDir(), "worktrees")
	if err := os.MkdirAll(worktreesDir, 0755); err != nil {
		t.Fatal(err)
	}

	runner := NewRunner(s, RunnerConfig{
		AgentNice:        -1, // fake agents must not depend on OS background scheduling
		EnvFile:          "",
		Workspaces:       workspaces,
		WorktreesDir:     worktreesDir,
		WorkspaceManager: mgr,
	})
	t.Cleanup(func() { runner.Shutdown() })
	return s, runner
}

func enableCommitMessageGeneration(t *testing.T, runner *Runner) {
	t.Helper()
	cmd := fakeCmdScript(t, `{"result":"wallfacer: generated commit","session_id":"abc123","stop_reason":"end_turn","is_error":false}`, 0)
	runner.backend = cmd.backend(t)
}

func TestHostCodexAuthStatus_Valid(t *testing.T) {
	t.Parallel()
	codexAuthDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(codexAuthDir, "auth.json"), []byte(`{"auth_mode":"chatgpt","tokens":{"access_token":"header.payload.sig","refresh_token":"rt"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	dataDir := t.TempDir()
	s, err := storetest.NewFileStore(t, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	r := NewRunner(s, RunnerConfig{CodexAuthPath: codexAuthDir})
	t.Cleanup(func() { r.Shutdown() })
	ok, reason := r.HostCodexAuthStatus(time.Now())
	if !ok {
		t.Fatalf("expected host codex auth to be valid, got false: %s", reason)
	}
}

func TestHostCodexAuthStatus_MissingTokens(t *testing.T) {
	t.Parallel()
	codexAuthDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(codexAuthDir, "auth.json"), []byte(`{"auth_mode":"chatgpt","tokens":{}}`), 0600); err != nil {
		t.Fatal(err)
	}
	dataDir := t.TempDir()
	s, err := storetest.NewFileStore(t, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	r := NewRunner(s, RunnerConfig{CodexAuthPath: codexAuthDir})
	t.Cleanup(func() { r.Shutdown() })
	ok, _ := r.HostCodexAuthStatus(time.Now())
	if ok {
		t.Fatalf("expected invalid host codex auth when no tokens are present")
	}
}

// ---------------------------------------------------------------------------
// Commit pipeline
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// Runner.Shutdown
// ---------------------------------------------------------------------------

// TestRunnerShutdownNoGoroutines verifies that Shutdown returns immediately
// when no background goroutines are tracked.
func TestRunnerShutdownNoGoroutines(t *testing.T) {
	t.Parallel()
	_, r := setupTestRunner(t, nil)
	done := make(chan struct{})
	go func() {
		defer close(done)
		r.Shutdown()
	}()
	select {
	case <-done:
		// success — returned without blocking
	case <-time.After(20 * time.Second):
		t.Fatal("Shutdown did not return promptly when no background goroutines exist")
	}
}

// TestRunnerShutdownWaitsForBackground verifies that Shutdown blocks until all
// tracked background goroutines finish, then returns.
func TestRunnerShutdownWaitsForBackground(t *testing.T) {
	t.Parallel()
	_, r := setupTestRunner(t, nil)
	started := make(chan struct{})
	finish := make(chan struct{})
	// Directly manipulate backgroundWg to simulate an in-flight background
	// goroutine (e.g. oversight generation) without launching a real agent.
	r.backgroundWg.Add("test:goroutine")
	go func() {
		defer r.backgroundWg.Done("test:goroutine")
		close(started)
		<-finish // hold until test releases it
	}()
	<-started // ensure goroutine is running before we call Shutdown
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		r.Shutdown()
	}()
	// Shutdown must be blocked while the background goroutine is still running.
	select {
	case <-shutdownDone:
		t.Fatal("Shutdown returned before the background goroutine finished")
	case <-time.After(100 * time.Millisecond):
		// expected: still waiting
	}
	// Release the goroutine and verify Shutdown now completes.
	close(finish)
	select {
	case <-shutdownDone:
		// success
	case <-time.After(20 * time.Second):
		t.Fatal("Shutdown did not return after the background goroutine finished")
	}
}

// TestRunnerShutdownCancelsBackgroundCtx verifies that calling Shutdown cancels
// shutdownCtx, which allows background goroutines that select on it to exit
// promptly — without the test needing to manually unblock them.
func TestRunnerShutdownCancelsBackgroundCtx(t *testing.T) {
	t.Parallel()
	_, r := setupTestRunner(t, nil)
	// Register a background goroutine that blocks until shutdownCtx is cancelled.
	r.backgroundWg.Add("test:shutdown-ctx")
	go func() {
		defer r.backgroundWg.Done("test:shutdown-ctx")
		<-r.shutdownCtx.Done()
	}()
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		r.Shutdown()
	}()
	select {
	case <-shutdownDone:
		// success — Shutdown returned promptly after cancelling shutdownCtx
	case <-time.After(20 * time.Second):
		t.Fatal("Shutdown did not return after cancelling shutdownCtx")
	}
	if err := r.shutdownCtx.Err(); err != context.Canceled {
		t.Fatalf("expected shutdownCtx.Err() == context.Canceled, got %v", err)
	}
}
