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

	"latere.ai/x/wallfacer/internal/account"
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
		return b.GenerateCommitMessage(context.Background(), "", prompts.CommitData{Prompt: request, DiffStat: "a.go | 1 +"})
	}},
	{"drift", true, func(b *bench) (string, error) {
		v, err := b.AssessDrift(context.Background(), "", request, []string{"a.go"}, []string{"a.go", "b.go"}, "+x")
		return v.Summary, err
	}},
	{"review", false, func(b *bench) (string, error) {
		res, err := b.Review(context.Background(), runner.ReviewTurn{On: harness.Claude, Prompt: request, Dir: b.dir, Deadline: time.Minute})
		return res.Text, err
	}},
	{"account check", false, func(b *bench) (string, error) {
		res, err := b.CheckAccount(context.Background(), account.Claude, b.cfg.EnvFile, request)
		return res.Answer, err
	}},
	{"session title", true, func(b *bench) (string, error) {
		return b.GenerateAgentSessionTitle(context.Background(), nil, request)
	}},
	{"answer", false, func(b *bench) (string, error) {
		res, err := b.Answer(context.Background(), runner.AnswerTurn{Activity: store.SandboxActivityNote, Prompt: request})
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

// TestEdge_DriftOfAnyLength checks that an agent that compares a spec with a change has all of
// the change, and no more tools than it needs to read it.
func TestEdge_DriftOfAnyLength(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		lines int
		tools string
	}{
		"short": {10, ""},
		"long":  {20_000, "Read,Grep,Glob"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newBench(t, nil, always(says(answer("drift", "it fits"))))
			diff := strings.Repeat("+a line\n", tc.lines) + "+the last one"
			if v, err := b.AssessDrift(context.Background(), "", request, nil, nil, diff); err != nil || v.Summary != "it fits" {
				t.Fatalf("verdict = %+v, %v", v, err)
			}
			l := b.launches()[0]
			if got := l.Args[slices.Index(l.Args, "--tools")+1]; got != tc.tools {
				t.Errorf("tools = %q, want %q", got, tc.tools)
			}
			if inPrompt, inFile := strings.Contains(l.Input, diff), l.Material["changes.diff"] == diff; inPrompt == inFile || inFile != (tc.tools != "") {
				t.Errorf("the change is in the prompt %v and in the file %v", inPrompt, inFile)
			}
			if !strings.Contains(l.Input, request) {
				t.Error("the spec is not in the prompt")
			}
		})
	}
}

// TestEdge_ReviewTurn checks where a critic and the author of the work are asked, that the
// author is a copy of the session that did it and changes nothing, and that what they used
// reaches the caller.
func TestEdge_ReviewTurn(t *testing.T) {
	t.Parallel()
	b := newBench(t, nil, always(says("fine"), says("fine")))
	for _, turn := range []runner.ReviewTurn{
		{On: harness.Claude, Prompt: "p", Dir: b.dir},
		{On: harness.Claude, Prompt: "p", Dir: b.dir, Reads: true, Session: "sess-1", Model: "sonnet"},
	} {
		res, err := b.Review(context.Background(), turn)
		if err != nil || res != (runner.ReviewAnswer{Text: "fine", InputTokens: 7, OutputTokens: 3, CostUSD: 0.5}) {
			t.Errorf("answer = %+v, %v, want the text with its usage", res, err)
		}
	}
	critic, author := b.launches()[0], b.launches()[1]
	for _, l := range []launch{critic, author} {
		if got, _ := filepath.EvalSymlinks(l.Dir); !sameFile(got, b.dir) {
			t.Errorf("ran in %q, want %q", got, b.dir)
		}
	}
	// To name a tool alone would take it away, and the whole session would be paid for again.
	const aside = "--model sonnet --resume sess-1 --fork-session --disallowedTools Edit(//**),Bash(**)"
	if got := strings.Join(author.Args, " "); !strings.Contains(got, aside) {
		t.Errorf("the author was started with %q, want %q in it", got, aside)
	}
	if got := strings.Join(critic.Args, " "); strings.Contains(got, "--resume") || strings.Contains(got, "--disallowedTools") {
		t.Errorf("the critic was started with %q, want all tools in its own session", got)
	}
}

// TestEdge_Answer checks that an agent which only answers has no tools and nothing around
// it, that its folder does not stay, and that what it used reaches the caller.
func TestEdge_Answer(t *testing.T) {
	t.Parallel()
	b := newBench(t, nil, always(says("fine"), reply{Stderr: "rate limit exceeded", Exit: 1}))
	res, err := b.Answer(context.Background(), runner.AnswerTurn{Activity: store.SandboxActivityNote, Prompt: request})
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
	if _, err := b.Answer(context.Background(), runner.AnswerTurn{Activity: store.SandboxActivityNote, Prompt: request}); !errors.Is(err, runner.ErrLimit) {
		t.Errorf("at the limit: %v", err)
	}
}

// TestEdge_AnswerOfSecondAccount checks that a second opinion comes from the account that
// takes over, and from the usual one where there is no other.
func TestEdge_AnswerOfSecondAccount(t *testing.T) {
	t.Parallel()
	turn := runner.AnswerTurn{Activity: store.SandboxActivityPullReview, Prompt: request, Second: true}
	b := newBench(t, nil, always(codexSays("from codex")))
	if res, err := b.Answer(t.Context(), turn); err != nil || res.Text != "from codex" || b.harnesses() != "codex" {
		t.Errorf("got %q, %v on %q, want codex alone", res.Text, err, b.harnesses())
	}
	b = newBench(t, nil, always(says("from claude")), func(c *runner.RunnerConfig) { delete(c.Binaries, harness.Codex) })
	if res, err := b.Answer(t.Context(), turn); err != nil || res.Text != "from claude" {
		t.Errorf("without another account: %q, %v", res.Text, err)
	}
}

// sameFile reports whether two paths lead to the same place.
func sameFile(a, b string) bool {
	ra, _ := filepath.EvalSymlinks(a)
	rb, _ := filepath.EvalSymlinks(b)
	return ra == rb
}

// TestEdge_SessionTitle checks that a blank message starts no agent, that
// quotes around the title are dropped, and that the model of the env file for
// small things is used.
func TestEdge_SessionTitle(t *testing.T) {
	t.Parallel()
	b := newBench(t, nil, always(codexSays(` 'Fix the login' `)), withEnv(t, "WALLFACER_SMALL_MODEL=openai/small-model"))
	if got, err := b.GenerateAgentSessionTitle(context.Background(), nil, " \n"); got != "" || err != nil || len(b.launches()) != 0 {
		t.Errorf("blank message: got %q, %v after %d launches, want nothing", got, err, len(b.launches()))
	}
	got, err := b.GenerateAgentSessionTitle(context.Background(), nil, "the login is broken")
	if err != nil || got != "Fix the login" {
		t.Fatalf("got %q, %v, want the bare title", got, err)
	}
	if args := strings.Join(b.launches()[0].Args, " "); b.harnesses() != "codex" || !strings.Contains(args, "small-model") {
		t.Errorf("ran %q with %q, want codex with small-model", b.harnesses(), args)
	}
}

// TestEdge_AccountCheck checks that an agent of the account is started with the binary of the
// runner and the settings of the file that is passed, and that the verdict is read from its
// answer. Nothing takes over for an account at its limit, since that one is asked about.
func TestEdge_AccountCheck(t *testing.T) {
	t.Parallel()
	b := newBench(t, nil, always(codexSays("PASS")), withEnv(t, "CODEX_DEFAULT_MODEL=saved-model"))
	file := filepath.Join(t.TempDir(), "test.env")
	writeFile(t, file, strings.ReplaceAll(readFile(b.cfg.EnvFile), "saved-model", "tried-model"))
	got, err := b.CheckAccount(context.Background(), account.OpenAI, file, "Reply with PASS.")
	if err != nil || got != (runner.AccountCheck{Answer: "PASS", Verdict: "pass"}) {
		t.Fatalf("got %+v, %v, want a pass", got, err)
	}
	if args := strings.Join(b.launches()[0].Args, " "); b.harnesses() != "codex" || !strings.Contains(args, "tried-model") {
		t.Errorf("ran %q with %q, want codex with tried-model", b.harnesses(), args)
	}

	b.follow(always(ends("rate limit exceeded", "", true)))
	if _, err := b.CheckAccount(context.Background(), account.Claude, file, "Reply with PASS."); err == nil || !strings.Contains(err.Error(), "rate limit") {
		t.Errorf("an account at its limit: %v", err)
	}
	if got := b.harnesses(); got != "codex claude" {
		t.Errorf("ran %q, want claude alone the second time", got)
	}
}

// TestEdge_ModelsOfAccounts checks that an agent is started with a model of its own
// account: the default of Claude means nothing to Cursor or to the programs of the others,
// which choose their model themselves.
func TestEdge_ModelsOfAccounts(t *testing.T) {
	t.Parallel()
	models := []string{"CLAUDE_DEFAULT_MODEL=claude-default", "CODEX_DEFAULT_MODEL=codex-default"}
	for account, want := range map[account.ID][2]string{
		account.Claude: {"claude claude-default", "claude claude-default"},
		account.OpenAI: {"codex codex-default", "codex codex-default"},
		account.Cursor: {"cursor ", "cursor "},
		account.Others: {"opencode ", "opencode "},
	} {
		t.Run(string(account), func(t *testing.T) {
			t.Parallel()
			b := newBench(t, nil, always(says("PASS"), says("A title")), withEnv(t, append(models, "WALLFACER_SMALL_MODEL="+string(account))...),
				func(c *runner.RunnerConfig) {
					for _, id := range []harness.ID{harness.Cursor, harness.OpenCode} {
						c.Binaries[id] = c.Binaries[harness.Claude]
					}
				})
			// Only the command lines matter, so the answers may be unreadable.
			_, _ = b.CheckAccount(context.Background(), account, b.cfg.EnvFile, "Reply with PASS.")
			_, _ = b.GenerateAgentSessionTitle(context.Background(), nil, "the login is broken")
			ran := b.launches()
			if len(ran) != 2 {
				t.Fatalf("%d launches, want a check and a title", len(ran))
			}
			for i, l := range ran {
				model := ""
				if k := slices.Index(l.Args, "--model"); k >= 0 {
					model = l.Args[k+1]
				}
				if got := l.Harness + " " + model; got != want[i] {
					t.Errorf("launch %d: %q, want %q", i+1, got, want[i])
				}
			}
		})
	}
}
