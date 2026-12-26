// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
)

// request is text every one-shot call below hands to its agent.
const request = "the caller's request"

// oneShots are the calls that run one agent outside any task.
var oneShots = []struct {
	name       string
	codexAfter bool // tries codex once claude reports a limit
	call       func(*bench) (string, error)
}{
	{"commit message", true, func(b *bench) (string, error) {
		return b.GenerateCommitMessage(context.Background(), prompts.CommitData{Prompt: request, DiffStat: "a.go | 1 +"})
	}},
	{"drift", true, func(b *bench) (string, error) {
		v, err := b.AssessDrift(context.Background(), request, []string{"a.go"}, []string{"a.go", "b.go"}, "+x")
		return v.Summary, err
	}},
	{"review critic", false, func(b *bench) (string, error) {
		res, err := b.RunCriticRound(context.Background(), request, harness.Claude, b.dir, time.Minute)
		return res.Text, err
	}},
	{"harness check", false, func(b *bench) (string, error) {
		res, err := b.CheckHarness(context.Background(), harness.Claude, b.cfg.EnvFile, request)
		return res.Answer, err
	}},
	{"session title", true, func(b *bench) (string, error) {
		return b.GenerateAgentSessionTitle(context.Background(), request)
	}},
	{"answer", false, func(b *bench) (string, error) {
		res, err := b.Answer(context.Background(), store.SandboxActivityNote, request)
		return res.Text, err
	}},
}

// answer is the agent text that makes a one-shot call return want.
func answer(name, want string) string {
	if name == "drift" {
		return `{"summary":"` + want + `"}`
	}
	return want
}

// TestEdge_OneShotReturnsTheAnswer checks each one-shot call: one launch of
// claude with the caller's text, and the agent's answer as the result.
func TestEdge_OneShotReturnsTheAnswer(t *testing.T) {
	t.Parallel()
	for _, tc := range oneShots {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			b := newBench(t, nil, always(says(answer(tc.name, "the answer"))))
			got, err := tc.call(b)
			if err != nil || got != "the answer" {
				t.Fatalf("got %q, %v, want the answer", got, err)
			}
			if got := b.harnesses(); got != "claude" {
				t.Fatalf("launched %q, want claude once", got)
			}
			if l := b.launches()[0]; !strings.Contains(strings.Join(l.Args, " ")+l.Input, request) {
				t.Errorf("arguments %q and input %q lack the caller's text", l.Args, l.Input)
			}
		})
	}
}

// TestEdge_OneShotFailures checks that an agent that cannot start, crashes, or
// prints nothing usable is an error that says why, without a second try.
func TestEdge_OneShotFailures(t *testing.T) {
	t.Parallel()
	for _, tc := range oneShots {
		cases := []struct {
			name  string
			reply reply
			want  string
		}{
			{"no output", reply{Stdout: " \n"}, "empty"},
			{"no record", reply{Stdout: "plain words"}, "pars"},
			{"crash", reply{Stderr: "segfault", Exit: 3}, "segfault"},
			{"crash on the way", reply{Stdout: started, Stderr: "segfault", Exit: 3}, "segfault"},
			{"agent error", ends("not signed in", "", true), "not signed in"},
		}
		for _, c := range cases {
			t.Run(tc.name+" "+c.name, func(t *testing.T) {
				t.Parallel()
				b := newBench(t, nil, always(c.reply))
				got, err := tc.call(b)
				if got != "" || err == nil || !strings.Contains(err.Error(), c.want) {
					t.Errorf("got %q, %v, want an error with %q", got, err, c.want)
				}
				if n := len(b.launches()); n != 1 {
					t.Errorf("launched %d times, want once", n)
				}
			})
		}
		t.Run(tc.name+" no binary", func(t *testing.T) {
			t.Parallel()
			b := newBench(t, nil, nil, func(c *runner.RunnerConfig) {
				c.Binaries = harness.Binaries{harness.Claude: filepath.Join(c.TmpDir, "gone")}
			})
			if got, err := tc.call(b); got != "" || err == nil || !strings.Contains(err.Error(), "there is no program at") {
				t.Errorf("got %q, %v, want the missing binary", got, err)
			}
		})
	}
}

// TestEdge_OneShotAtTheLimit checks the calls that go on with codex after
// claude hits its limit, and that a review critic stays on its harness.
func TestEdge_OneShotAtTheLimit(t *testing.T) {
	t.Parallel()
	for _, tc := range oneShots {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			b := newBench(t, nil, always(reply{Stderr: "rate limit exceeded", Exit: 1}, codexSays(answer(tc.name, "from codex"))))
			got, err := tc.call(b)
			if !tc.codexAfter {
				if err == nil || b.harnesses() != "claude" {
					t.Errorf("got %q, %v on %q, want an error from claude alone", got, err, b.harnesses())
				}
				return
			}
			if err != nil || got != "from codex" || b.harnesses() != "claude codex" {
				t.Errorf("got %q, %v on %q, want codex's answer after claude", got, err, b.harnesses())
			}
		})
	}
}

// TestEdge_UnusableAnswers checks answers the caller cannot use: a commit
// message without text and a drift verdict that is no JSON.
func TestEdge_UnusableAnswers(t *testing.T) {
	t.Parallel()
	b := newBench(t, nil, always(says(" `` "), says("verdict: {summary: fine}")))
	if got, err := oneShots[0].call(b); got != "" || err == nil || !strings.Contains(err.Error(), "blank") {
		t.Errorf("commit message = %q, %v, want a blank result refused", got, err)
	}
	if got, err := oneShots[1].call(b); got != "" || err == nil || !strings.Contains(err.Error(), "verdict") {
		t.Errorf("drift = %q, %v, want the verdict refused", got, err)
	}
}

// TestEdge_CriticRound checks where a critic runs and that its tokens and cost
// reach the caller.
func TestEdge_CriticRound(t *testing.T) {
	t.Parallel()
	b := newBench(t, nil, always(says("fine")))
	res, err := b.RunCriticRound(context.Background(), "p", harness.Claude, b.dir, 0)
	if err != nil || res != (runner.CriticRoundResult{Text: "fine", InputTokens: 7, OutputTokens: 3, CostUSD: 0.5}) {
		t.Errorf("round = %+v, %v, want the text with its usage", res, err)
	}
	if got, _ := filepath.EvalSymlinks(b.launches()[0].Dir); !sameFile(got, b.dir) {
		t.Errorf("ran in %q, want %q", got, b.dir)
	}
}

// TestEdge_Answer checks that an agent which only answers has no tools and nothing around
// it, that its folder does not stay, and that what it used reaches the caller.
func TestEdge_Answer(t *testing.T) {
	t.Parallel()
	b := newBench(t, nil, always(says("fine"), reply{Stderr: "rate limit exceeded", Exit: 1}))
	res, err := b.Answer(context.Background(), store.SandboxActivityNote, request)
	if u := res.Usage; err != nil || u.InputTokens != 7 || u.OutputTokens != 3 || u.CostUSD != 0.5 || u.SubAgent != store.SandboxActivityNote || u.Sandbox != harness.Claude || u.Timestamp.IsZero() {
		t.Errorf("answer = %+v, %v, want the text with its usage", res, err)
	}
	l := b.launches()[0]
	if k := slices.Index(l.Args, "--tools"); k < 0 || l.Args[k+1] != "" || l.Input != request {
		t.Errorf("ran with %q and %q, want no tools and the prompt as input", l.Args, l.Input)
	}
	if _, err := os.Stat(l.Dir); !l.Empty || !os.IsNotExist(err) {
		t.Errorf("ran in %q, empty = %v, afterwards %v; want an empty folder that is gone", l.Dir, l.Empty, err)
	}
	if _, err := b.Answer(context.Background(), store.SandboxActivityNote, request); !errors.Is(err, runner.ErrLimit) {
		t.Errorf("at the limit: %v", err)
	}
}

// sameFile reports whether two paths lead to the same place.
func sameFile(a, b string) bool {
	ra, _ := filepath.EvalSymlinks(a)
	rb, _ := filepath.EvalSymlinks(b)
	return ra == rb
}

// TestEdge_SessionTitle checks that a blank message starts no agent, that
// quotes around the title are dropped, and that the title harness and model of
// the env file are used.
func TestEdge_SessionTitle(t *testing.T) {
	t.Parallel()
	b := newBench(t, nil, always(codexSays(` 'Fix the login' `)), withEnv(t, "WALLFACER_SANDBOX_TITLE=codex", "CODEX_TITLE_MODEL=small-model"))
	if got, err := b.GenerateAgentSessionTitle(context.Background(), " \n"); got != "" || err != nil || len(b.launches()) != 0 {
		t.Errorf("blank message: got %q, %v after %d launches, want nothing", got, err, len(b.launches()))
	}
	got, err := b.GenerateAgentSessionTitle(context.Background(), "the login is broken")
	if err != nil || got != "Fix the login" {
		t.Fatalf("got %q, %v, want the bare title", got, err)
	}
	if args := strings.Join(b.launches()[0].Args, " "); b.harnesses() != "codex" || !strings.Contains(args, "small-model") {
		t.Errorf("ran %q with %q, want codex with small-model", b.harnesses(), args)
	}
}

// TestEdge_HarnessCheck checks that the agent of the harness is started with
// the binary of the runner and the settings of the file that is passed, and that
// the verdict is read from its answer.
func TestEdge_HarnessCheck(t *testing.T) {
	t.Parallel()
	b := newBench(t, nil, always(codexSays("PASS")), withEnv(t, "CODEX_DEFAULT_MODEL=saved-model"))
	file := filepath.Join(t.TempDir(), "test.env")
	writeFile(t, file, strings.ReplaceAll(readFile(b.cfg.EnvFile), "saved-model", "tried-model"))
	got, err := b.CheckHarness(context.Background(), harness.Codex, file, "Reply with PASS.")
	if err != nil || got != (runner.HarnessCheck{Answer: "PASS", Verdict: "pass"}) {
		t.Fatalf("got %+v, %v, want a pass", got, err)
	}
	if args := strings.Join(b.launches()[0].Args, " "); b.harnesses() != "codex" || !strings.Contains(args, "tried-model") {
		t.Errorf("ran %q with %q, want codex with tried-model", b.harnesses(), args)
	}
	if _, err := b.CheckHarness(context.Background(), harness.Topos, file, "Reply with PASS."); err == nil {
		t.Error("topos without a key: no error")
	}
}

// TestEdge_ModelOfAnotherHarness checks that an agent is started with a model
// of its own harness: the default of Claude means nothing to Cursor, OpenCode
// or Pi, which choose their model themselves.
func TestEdge_ModelOfAnotherHarness(t *testing.T) {
	t.Parallel()
	models := []string{"CLAUDE_DEFAULT_MODEL=claude-default", "CLAUDE_TITLE_MODEL=claude-title", "CODEX_DEFAULT_MODEL=codex-default"}
	for id, want := range map[harness.ID][2]string{
		harness.Claude: {"claude-default", "claude-title"},
		harness.Codex:  {"codex-default", "codex-default"},
		harness.Cursor: {}, harness.OpenCode: {}, harness.Pi: {},
	} {
		t.Run(string(id), func(t *testing.T) {
			t.Parallel()
			b := newBench(t, nil, always(says("PASS"), says("A title")), withEnv(t, append(models, "WALLFACER_SANDBOX_TITLE="+string(id))...),
				func(c *runner.RunnerConfig) {
					for _, id := range []harness.ID{harness.Cursor, harness.OpenCode, harness.Pi} {
						c.Binaries[id] = c.Binaries[harness.Claude]
					}
				})
			// Only the command lines matter, so the answers may be unreadable.
			_, _ = b.CheckHarness(context.Background(), id, b.cfg.EnvFile, "Reply with PASS.")
			_, _ = b.GenerateAgentSessionTitle(context.Background(), "the login is broken")
			ran := b.launches()
			if len(ran) != 2 {
				t.Fatalf("%d launches, want a check and a title", len(ran))
			}
			for i, l := range ran {
				got := ""
				if k := slices.Index(l.Args, "--model"); k >= 0 {
					got = l.Args[k+1]
				}
				if l.Harness != string(id) || got != want[i] {
					t.Errorf("launch %d: %s with model %q, want %s with %q", i+1, l.Harness, got, id, want[i])
				}
			}
		})
	}
}
