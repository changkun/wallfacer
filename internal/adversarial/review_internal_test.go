// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package adversarial

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"latere.ai/x/topos/adversarial"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/runner/runnertest"
)

// TestHarnessCritic_RunsInThrowawayCwd proves the critic is invoked in the
// throwaway worktree it was built with (overriding CriticInput.Cwd, the real
// tree) on the harness it was built with.
func TestHarnessCritic_RunsInThrowawayCwd(t *testing.T) {
	var gotCwd string
	var gotSb harness.ID
	mock := &runnertest.MockRunner{
		RunCriticRoundFn: func(_ context.Context, _ string, sb harness.ID, cwd string, _ time.Duration) (runner.CriticRoundResult, error) {
			gotCwd, gotSb = cwd, sb
			return runner.CriticRoundResult{
				Text:        "## attack\nfound a bug",
				InputTokens: 100, OutputTokens: 20, CostUSD: 0.03,
			}, nil
		},
	}
	c := NewHarnessCritic(mock, harness.Codex, "/wt/task/.review-critic-abcd1234")
	res, err := c.Round(context.Background(), adversarial.CriticInput{
		Cwd:       "/wt/task/repo", // the real worktree — must NOT be used
		DiffPatch: "+x := 1",
	})
	if err != nil {
		t.Fatalf("Round: %v", err)
	}
	if gotCwd != "/wt/task/.review-critic-abcd1234" {
		t.Errorf("critic cwd = %q, want the throwaway worktree (not the real tree)", gotCwd)
	}
	if gotSb != harness.Codex {
		t.Errorf("critic harness = %q, want codex", gotSb)
	}
	if res == nil || res.Markdown == "" {
		t.Error("expected critic markdown in the result")
	}
	// Usage must be reported back to review, not dropped.
	if res.Usage.Input != 100 || res.Usage.Output != 20 || res.USD != 0.03 {
		t.Errorf("critic usage not reported: usage=%+v usd=%v", res.Usage, res.USD)
	}
}

// TestHarnessCritic_FallsBackToInputCwd proves an empty override cwd falls back
// to CriticInput.Cwd (the patch-only / no-isolation path).
func TestHarnessCritic_FallsBackToInputCwd(t *testing.T) {
	var gotCwd string
	mock := &runnertest.MockRunner{
		RunCriticRoundFn: func(_ context.Context, _ string, _ harness.ID, cwd string, _ time.Duration) (runner.CriticRoundResult, error) {
			gotCwd = cwd
			return runner.CriticRoundResult{Text: "ok"}, nil
		},
	}
	c := NewHarnessCritic(mock, harness.Claude, "")
	if _, err := c.Round(context.Background(), adversarial.CriticInput{Cwd: "/fallback"}); err != nil {
		t.Fatalf("Round: %v", err)
	}
	if gotCwd != "/fallback" {
		t.Errorf("critic cwd = %q, want /fallback", gotCwd)
	}
}

// TestCriticHarnessForFork_Rotates proves forks get diverse harnesses rather
// than the same model sampled twice.
func TestCriticHarnessForFork_Rotates(t *testing.T) {
	v := &ReviewVerifier{criticHarnesses: []harness.ID{harness.Claude, harness.Codex}}
	want := map[int]harness.ID{1: harness.Claude, 2: harness.Codex, 3: harness.Claude, 4: harness.Codex}
	for fork, w := range want {
		if got := v.criticHarnessForFork(fork); got != w {
			t.Errorf("fork %d -> %q, want %q", fork, got, w)
		}
	}
	// Empty rotation falls back to Claude rather than panicking on modulo-by-zero.
	if got := (&ReviewVerifier{}).criticHarnessForFork(1); got != harness.Claude {
		t.Errorf("empty rotation fork 1 -> %q, want claude", got)
	}
}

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

// TestNewReviewVerifier_DefaultsToClaude proves the variadic constructor degrades
// to a single Claude critic when no harnesses are supplied.
func TestNewReviewVerifier_DefaultsToClaude(t *testing.T) {
	v, ok := NewReviewVerifier(&runnertest.MockRunner{}).(*ReviewVerifier)
	if !ok {
		t.Fatal("NewReviewVerifier did not return *ReviewVerifier")
	}
	if got := v.criticHarnessForFork(2); got != harness.Claude {
		t.Errorf("default rotation -> %q, want claude", got)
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
