// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package adversarial_test

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/adversarial"
	"latere.ai/x/wallfacer/internal/adversarial/adversarialtest"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/runner/runnertest"
)

const again = "# Critic 1 - round 3 attacks\n\naspect: functional-logic\n\n" +
	"## c1-1 [main.go:3] (re-attack)\n\nclaim: the second operand is read and thrown away\n\n" +
	"expected violation: add(1, 2) returns 1\n\nreproduction:\n```\ngo test -run TestAdd\n```\n"

// review runs a review of work that an agent on a harness did, on a computer that has the
// programs and a key for each account. It returns what was asked of the agents of both
// sides. The critics find a fault and insist on it.
func review(t *testing.T, author harness.ID, in adversarial.VerifyInput, programs ...harness.ID) (turns []runner.ReviewTurn, res *adversarial.VerifyResult) {
	t.Helper()
	adversarialtest.NeedEngine(t)
	in.Cwd, _ = taskWorktree(t)
	in.Author, in.SessionID, in.StateDir = author, "sess-1", t.TempDir()
	in.TaskPrompt, in.DiffPatch = "make add return the sum", "+return a"
	answers := 0
	computer := runnertest.Ready()
	computer.Binaries = runnertest.Programs(programs...)
	res, err := adversarial.NewReviewVerifier(&runnertest.MockRunner{
		On: computer,
		ReviewFn: func(_ context.Context, turn runner.ReviewTurn) (runner.ReviewAnswer, error) {
			turns = append(turns, turn)
			said := runner.ReviewAnswer{InputTokens: 10, OutputTokens: 5, CacheReadTokens: 9000, CacheCreateTokens: 700}
			switch {
			case turn.Reads:
				answers++
				said.Text = fmt.Sprintf("rebut c1-1: main.go:7 adds it, answer %d", answers)
			case strings.Contains(turn.Prompt, "# Prior rounds"):
				said.Text = again
			default:
				said.Text = oneAttack
			}
			return said, nil
		},
	}).Verify(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	for i := range turns {
		if turns[i].Dir != in.Cwd {
			if filepath.Dir(turns[i].Dir) != filepath.Dir(in.Cwd) {
				t.Errorf("turn %d is in %q, neither the work nor a copy beside it", i, turns[i].Dir)
			}
			turns[i].Dir = "a copy"
		} else {
			turns[i].Dir = "the work"
		}
	}
	return turns, res
}

func ofAuthor(turns []runner.ReviewTurn) []runner.ReviewTurn {
	return slices.DeleteFunc(slices.Clone(turns), func(t runner.ReviewTurn) bool { return !t.Reads })
}

// The author of the work reads what the critic has written, and later also what both have
// said since. It answers in a copy of its session where that is possible, and in any other
// case it is told the task and the change.
func TestReview_TheAuthorAnswersTheCritic(t *testing.T) {
	for on, want := range map[harness.ID]struct{ session, dir string }{
		harness.Claude: {"sess-1", "the work"},
		harness.Codex:  {"", "a copy"},
		harness.Pi:     {"", "a copy"},
	} {
		t.Run(string(on), func(t *testing.T) {
			turns, _ := review(t, on, adversarial.VerifyInput{MaxRounds: 4, Model: "of the work"})
			answers := ofAuthor(turns)
			if len(turns) != 4 || len(answers) != 2 {
				t.Fatalf("%d turns with %d of the author, want 4 with 2", len(turns), len(answers))
			}
			for i, a := range answers {
				if a.On != on || a.Session != want.session || a.Dir != want.dir {
					t.Errorf("answer %d on %q in session %q and %s, want %q in session %q and %s", i, a.On, a.Session, a.Dir, on, want.session, want.dir)
				}
				if inSession := a.Model == "of the work"; inSession != (a.Session != "") {
					t.Errorf("answer %d on the model %q", i, a.Model)
				}
				told := strings.Contains(a.Prompt, "make add return the sum") && strings.Contains(a.Prompt, "+return a")
				if knows := a.Session != ""; told == knows {
					t.Errorf("answer %d has the task and the change in its prompt: %v, in the session: %v", i, told, knows)
				}
				if !strings.Contains(a.Prompt, "the sum ignores its second operand") || !strings.Contains(a.Prompt, `"rebut c1-2:"`) {
					t.Errorf("answer %d does not know what the critic wrote, or in which form to answer:\n%s", i, a.Prompt)
				}
			}
			for _, said := range []string{"answer 1", "read and thrown away"} {
				if strings.Contains(answers[0].Prompt, said) || !strings.Contains(answers[1].Prompt, said) {
					t.Errorf("%q is not in the second prompt alone", said)
				}
			}
		})
	}
}

// Critics speak on the account that did the work, and in turns on the one that takes over
// for it, when that is ready. The author answers each of them for itself.
func TestReview_WhoTheCriticsAre(t *testing.T) {
	for name, tc := range map[string]struct {
		author   harness.ID
		programs []harness.ID
		want     []harness.ID
	}{
		"two accounts":        {harness.Claude, []harness.ID{harness.Claude, harness.Codex}, []harness.ID{harness.Claude, harness.Codex}},
		"only the author's":   {harness.Claude, []harness.ID{harness.Claude}, []harness.ID{harness.Claude, harness.Claude}},
		"none takes over":     {harness.Codex, []harness.ID{harness.Claude, harness.Codex}, []harness.ID{harness.Codex, harness.Codex}},
		"a program of others": {harness.OpenCode, []harness.ID{harness.OpenCode}, []harness.ID{harness.OpenCode, harness.OpenCode}},
	} {
		t.Run(name, func(t *testing.T) {
			turns, _ := review(t, tc.author, adversarial.VerifyInput{ForkCount: 2, MaxRounds: 2}, tc.programs...)
			var critics []harness.ID
			for _, turn := range turns {
				if !turn.Reads {
					critics = append(critics, turn.On)
				}
			}
			if !slices.Equal(critics, tc.want) {
				t.Errorf("the critics are on %q, want %q", critics, tc.want)
			}
			if second := ofAuthor(turns)[1]; second.On != tc.author || strings.Contains(second.Prompt, "answer 1") {
				t.Errorf("the second critic is answered on %q with what was said to the first:\n%s", second.On, second.Prompt)
			}
		})
	}
}

// The author answers in a long session that is read from the cache each time.
// The token budget counts that no more than it does for the critics, and the
// caller still learns of it.
func TestReview_CacheTokensAreNotInTheBudget(t *testing.T) {
	_, res := review(t, harness.Claude, adversarial.VerifyInput{MaxRounds: 4, CostCapTokens: 500})
	if res.Stopped != "" {
		t.Errorf("stopped by %q after a few new tokens, want a finished review", res.Stopped)
	}
	if want := (adversarial.CacheTokens{Read: 2 * 9000, Creation: 2 * 700}); res.Unbudgeted != want {
		t.Errorf("left out of the budget: %+v, want the two answers, %+v", res.Unbudgeted, want)
	}
}
