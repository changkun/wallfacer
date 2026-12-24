// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package adversarial

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"latere.ai/x/topos/adversarial"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/runner"
)

// oneAttack is a critic reply that raises one attack the engine keeps: it
// carries a claim and a reproduction.
const oneAttack = "# Critic 1 - round 1 attacks\n\naspect: functional-logic\n\n" +
	"## c1-1 [main.go:3]\n\nclaim: the sum ignores its second operand\n\n" +
	"expected violation: add(1, 2) returns 1\n\nreproduction:\n```\ngo test -run TestAdd\n```\n"

// taskWorktree returns a git repository with one commit, standing in for the
// worktree of a finished task, and a function that lists what lies beside it.
func taskWorktree(t *testing.T) (repo string, siblings func() []string) {
	t.Helper()
	parent := t.TempDir()
	repo = filepath.Join(parent, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"init", "-b", "main"},
		{"-c", "user.name=t", "-c", "user.email=t@t", "commit", "--allow-empty", "-m", "init"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return repo, func() []string {
		entries, err := os.ReadDir(parent)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, e := range entries {
			if e.Name() != "repo" {
				names = append(names, e.Name())
			}
		}
		return names
	}
}

// TestEdge_VerifyReportsTheOpenAttack runs a debate of one critic round, which
// ends before the proposer's turn, and checks what the caller gets back: the
// number of open attacks, the claim of the worst one, the spend of the critic
// and the session folder. It also checks where the critic ran and that its
// throwaway worktree is gone afterwards.
func TestEdge_VerifyReportsTheOpenAttack(t *testing.T) {
	repo, siblings := taskWorktree(t)
	var prompt, cwd string
	var sb harness.ID
	var cwdExisted bool
	mock := &runner.MockRunner{
		RunCriticRoundFn: func(_ context.Context, p string, id harness.ID, dir string, _ time.Duration) (runner.CriticRoundResult, error) {
			prompt, sb, cwd = p, id, dir
			_, err := os.Stat(filepath.Join(dir, ".git"))
			cwdExisted = err == nil
			return runner.CriticRoundResult{Text: oneAttack, InputTokens: 10, OutputTokens: 5, CostUSD: 0.25}, nil
		},
	}
	stateDir := filepath.Join(t.TempDir(), "state")
	res, err := NewReviewVerifier(mock, harness.Codex).Verify(context.Background(), VerifyInput{
		TaskPrompt: "make add return the sum",
		Criteria:   "add(1, 2) is 3",
		SessionID:  "sess-1",
		DiffPatch:  "+return a",
		Cwd:        repo,
		StateDir:   stateDir,
		ForkCount:  1,
		MaxRounds:  1,
	})
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if res.Unresolved != 1 || !strings.Contains(res.Headline, "ignores its second operand") || res.USD != 0.25 {
		t.Errorf("result = %+v, want one unresolved attack, its claim as headline and 0.25 USD", res)
	}
	if rel, err := filepath.Rel(stateDir, res.SessionDir); err != nil || strings.HasPrefix(rel, "..") {
		t.Errorf("session dir %q is not under the state dir %q", res.SessionDir, stateDir)
	}
	if _, err := os.Stat(filepath.Join(res.SessionDir, "end.json")); err != nil {
		t.Errorf("the session has no end record: %v", err)
	}
	if sb != harness.Codex {
		t.Errorf("critic harness = %q, want the configured codex", sb)
	}
	for _, want := range []string{"make add return the sum", "## Acceptance Criteria", "add(1, 2) is 3", "+return a"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the critic prompt lacks %q", want)
		}
	}
	if cwd == repo || filepath.Dir(cwd) != filepath.Dir(repo) || !cwdExisted {
		t.Errorf("critic ran in %q (checkout present: %v), want a checkout beside %q", cwd, cwdExisted, repo)
	}
	if left := siblings(); len(left) != 0 {
		t.Errorf("left beside the task worktree: %v", left)
	}
}

// TestEdge_VerifyFailures checks the runs that end without a result: which
// error comes back, that no critic starts without a throwaway worktree, and
// that a failed debate leaves no worktree behind.
func TestEdge_VerifyFailures(t *testing.T) {
	repo, siblings := taskWorktree(t)
	criticErr := errors.New("critic crashed")
	calls := 0
	v := NewReviewVerifier(&runner.MockRunner{
		RunCriticRoundFn: func(context.Context, string, harness.ID, string, time.Duration) (runner.CriticRoundResult, error) {
			calls++
			return runner.CriticRoundResult{}, criticErr
		},
	})

	t.Run("no session to fork is a skip", func(t *testing.T) {
		res, err := v.Verify(context.Background(), VerifyInput{Cwd: repo, StateDir: t.TempDir()})
		if res != nil || err != nil {
			t.Errorf("Verify = %v, %v, want nil, nil", res, err)
		}
	})
	t.Run("no repository to copy", func(t *testing.T) {
		res, err := v.Verify(context.Background(), VerifyInput{SessionID: "s", Cwd: t.TempDir(), StateDir: t.TempDir()})
		if res != nil || err == nil || !strings.Contains(err.Error(), "create critic worktree") {
			t.Errorf("Verify = %v, %v, want the worktree error", res, err)
		}
	})
	if calls != 0 {
		t.Fatalf("the critic ran %d times without a worktree of its own", calls)
	}
	t.Run("critic fails", func(t *testing.T) {
		res, err := v.Verify(context.Background(), VerifyInput{
			SessionID: "s", Cwd: repo, StateDir: t.TempDir(), MaxRounds: 1,
		})
		if res != nil || !errors.Is(err, criticErr) {
			t.Errorf("Verify = %v, %v, want the critic's error", res, err)
		}
		if left := siblings(); len(left) != 0 {
			t.Errorf("left beside the task worktree: %v", left)
		}
	})
}

// TestEdge_BuildTaskContext checks that a task without criteria is described by
// its prompt alone and that criteria get a section of their own.
func TestEdge_BuildTaskContext(t *testing.T) {
	if got := buildTaskContext("do it", ""); got != "do it" {
		t.Errorf("without criteria = %q, want the prompt", got)
	}
	want := "do it\n\n## Acceptance Criteria\n\nit is done"
	if got := buildTaskContext("do it", "it is done"); got != want {
		t.Errorf("with criteria = %q, want %q", got, want)
	}
}

// TestEdge_NewSessionProposerNeedsASession checks that there is a proposer
// exactly when there is a session to fork.
func TestEdge_NewSessionProposerNeedsASession(t *testing.T) {
	if p := NewSessionProposer("", t.TempDir()); p != nil {
		t.Errorf("proposer without a session = %v, want nil", p)
	}
	if p := NewSessionProposer("sess", t.TempDir()); p == nil {
		t.Error("no proposer for a session")
	}
}

// TestEdge_CriticHarnessBelowTheFirstFork checks that an index below the first
// fork maps to the first harness.
func TestEdge_CriticHarnessBelowTheFirstFork(t *testing.T) {
	v := &ReviewVerifier{criticHarnesses: []harness.ID{harness.Codex, harness.Claude}}
	for _, idx := range []int{0, -3} {
		if got := v.criticHarnessForFork(idx); got != harness.Codex {
			t.Errorf("fork %d = %q, want codex", idx, got)
		}
	}
}

// TestEdge_CriticRoundPassesDeadlineAndError checks that the engine's deadline
// reaches the runner, that a round without one gets five minutes, and that the
// runner's error is returned as it is.
func TestEdge_CriticRoundPassesDeadlineAndError(t *testing.T) {
	wantErr := errors.New("launch refused")
	for in, want := range map[time.Duration]time.Duration{0: 5 * time.Minute, time.Second: time.Second} {
		var got time.Duration
		c := NewHarnessCritic(&runner.MockRunner{
			RunCriticRoundFn: func(_ context.Context, _ string, _ harness.ID, _ string, d time.Duration) (runner.CriticRoundResult, error) {
				got = d
				return runner.CriticRoundResult{}, wantErr
			},
		}, harness.Claude, "")
		res, err := c.Round(context.Background(), adversarial.CriticInput{Deadline: in})
		if res != nil || !errors.Is(err, wantErr) {
			t.Errorf("Round = %v, %v, want the runner's error", res, err)
		}
		if got != want {
			t.Errorf("deadline %v reached the runner as %v, want %v", in, got, want)
		}
	}
}
