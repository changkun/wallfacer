// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package adversarial

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestNewCriticWorktree_CreatesAndCleansUp proves the throwaway worktree is
// created at HEAD outside the source tree and fully removed by cleanup, so a
// full-permission critic never touches (or leaves a branch on) the real tree.
func TestNewCriticWorktree_CreatesAndCleansUp(t *testing.T) {
	repo := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	gitEnv := append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		cmd.Env = gitEnv
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	runGit("init")
	runGit("commit", "--allow-empty", "-m", "init")

	path, cleanup, err := newCriticWorktree(t.Context(), repo)
	if err != nil {
		t.Fatalf("newCriticWorktree: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("throwaway worktree not created: %v", err)
	}
	if strings.HasPrefix(path, repo+string(os.PathSeparator)) {
		t.Errorf("throwaway %q is inside the source worktree %q", path, repo)
	}

	cleanup()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("throwaway worktree not removed by cleanup: stat err=%v", err)
	}
}

// TestStopReason_OnlyACompleteRunHasNone treats an ending it does not know as one
// that came too early.
func TestStopReason_OnlyACompleteRunHasNone(t *testing.T) {
	for termination, want := range map[string]StopReason{
		"steady-state":     "",
		"max-turn":         "",
		"cost-cap":         StoppedByCostCap,
		"malformed-output": StoppedByBadOutput,
		"interrupted":      StoppedByInterrupt,
		"something new":    "something new",
	} {
		if got := stopReason(termination); got != want {
			t.Errorf("stopReason(%q) = %q, want %q", termination, got, want)
		}
	}
}
