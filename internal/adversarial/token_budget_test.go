// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package adversarial_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/adversarial"
	"latere.ai/x/wallfacer/internal/adversarial/adversarialtest"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/runner/runnertest"
)

// Started as "claude", the test binary answers for the author of the work.
func init() {
	if strings.HasPrefix(filepath.Base(os.Args[0]), "claude") {
		fmt.Println(`{"type":"result","session_id":"fork-1","result":"I looked at the claim and it holds.","total_cost_usd":0.5,` +
			`"usage":{"input_tokens":10,"output_tokens":5,"cache_read_input_tokens":9000,"cache_creation_input_tokens":700}}`)
		os.Exit(0)
	}
}

// The author answers in a long session that is read from the cache each time.
// The token budget counts that no more than it does for the critics, and the
// caller still learns of it.
func TestVerify_CacheTokensAreNotInTheBudget(t *testing.T) {
	adversarialtest.NeedEngine(t)
	repo, _ := taskWorktree(t)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	binary, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	name := "claude"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, name), binary, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	mock := &runnertest.MockRunner{
		RunCriticRoundFn: func(context.Context, string, harness.ID, string, time.Duration) (runner.CriticRoundResult, error) {
			return runner.CriticRoundResult{Text: oneAttack, InputTokens: 10, OutputTokens: 5, CacheReadTokens: 9000}, nil
		},
	}
	res, err := adversarial.NewReviewVerifier(mock).Verify(t.Context(), adversarial.VerifyInput{
		SessionID: "sess-1", DiffPatch: "+return a", Cwd: repo, StateDir: t.TempDir(),
		ForkCount: 1, MaxRounds: 4, CostCapTokens: 500,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Stopped != "" {
		t.Errorf("stopped by %q after a few new tokens, want a finished review", res.Stopped)
	}
	if want := (adversarial.CacheTokens{Read: 2 * 9000, Creation: 2 * 700}); res.Unbudgeted != want {
		t.Errorf("left out of the budget: %+v, want the two answers, %+v", res.Unbudgeted, want)
	}
}
