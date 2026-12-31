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

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/account"
	"latere.ai/x/wallfacer/internal/atwork"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/store"
)

// request is text every one-shot call below hands to its agent.
const request = "the caller's request"

// A oneShot is a call that runs one agent.
type oneShot struct {
	name       string
	codexAfter bool // tries codex once claude reports a limit
	call       func(*bench) (string, error)
}

// oneShots are those that are no turn of a task.
var oneShots = []oneShot{
	{"commit message", true, func(b *bench) (string, error) {
		return b.GenerateCommitMessage(context.Background(), runner.Job{At: aChat, Book: b.book}, prompts.CommitData{Prompt: request, DiffStat: "a.go | 1 +"})
	}},
	{"drift", true, func(b *bench) (string, error) {
		v, err := b.AssessDrift(context.Background(), spec.DriftTestInput{Task: b.finished(), SpecBody: request, Affects: []string{"a.go"}, ChangedFiles: []string{"a.go", "b.go"}, Diff: "+x"})
		return v.Summary, err
	}},
	{"account check", false, func(b *bench) (string, error) {
		res, err := b.CheckAccount(context.Background(), account.Claude, b.saved(), request)
		return res.Answer, err
	}},
	{"session title", true, func(b *bench) (string, error) {
		return b.GenerateAgentSessionTitle(context.Background(), runner.Job{At: aChat, Book: b.book}, request)
	}},
	{"answer", false, func(b *bench) (string, error) {
		return b.Answer(context.Background(), aboutNote(b, request))
	}},
}

// saved returns the settings of the runner.
func (b *bench) saved() envconfig.Settings {
	b.t.Helper()
	saved, err := envconfig.With(b.cfg.EnvFile, envconfig.Updates{})
	if err != nil {
		b.t.Fatal(err)
	}
	return saved
}

// aChat is what an agent works at that names a chat or writes a message for its commit.
var aChat = atwork.Piece{Kind: atwork.Chat, ID: "chat-1", Workspace: "w"}

// aboutNote is a question about a note.
func aboutNote(b *bench, prompt string) runner.AnswerTurn {
	at := atwork.Piece{Kind: atwork.Note, ID: "note-1", Name: "Monday", Workspace: "w"}
	return runner.AnswerTurn{At: at, Book: b.book, Activity: store.SandboxActivityNote, Prompt: prompt}
}

// finished adds a task that is done and returns its ID.
func (b *bench) finished() uuid.UUID {
	return b.addTask(store.TaskStatusDone, store.TaskCreateOptions{}).ID
}

// onlyTask returns the one task of the bench.
func (b *bench) onlyTask() store.Task {
	b.t.Helper()
	all := b.store.ListTasks(context.Background(), true)
	if len(all) != 1 {
		b.t.Fatalf("%d tasks, want one", len(all))
	}
	return all[0]
}

// book keeps what the workspace of the bench has to pay.
func (b *bench) book(used store.TurnUsageRecord) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.booked = append(b.booked, used)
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

// TestEdge_OneShotUse checks that what each agent has used is booked under its activity, also when
// it has failed: with the task for the check of its spec, and with the workspace for the others.
func TestEdge_OneShotUse(t *testing.T) {
	t.Parallel()
	for name, activity := range map[string]store.SandboxActivity{
		"commit message": store.SandboxActivityCommitMessage, "session title": store.SandboxActivityTitle,
		"answer": store.SandboxActivityNote, "drift": store.SandboxActivitySpecCheck,
	} {
		for end, reply := range map[string]reply{"done": says(answer(name, "fine")), "failed": ends("no", "", true)} {
			t.Run(name+" "+end, func(t *testing.T) {
				t.Parallel()
				b := newBench(t, nil, always(reply))
				tc := oneShots[slices.IndexFunc(oneShots, func(c oneShot) bool { return c.name == name })]
				if _, err := tc.call(b); (err != nil) != (end == "failed") {
					t.Fatal(err)
				}
				if name == "drift" {
					task := b.onlyTask()
					if u := task.UsageBreakdown[activity]; len(b.booked) != 0 || u.CostUSD != 0.5 || u.InputTokens != 7 {
						t.Errorf("the task has %+v, the workspace %+v", task.UsageBreakdown, b.booked)
					}
					return
				}
				if len(b.booked) != 1 {
					t.Fatalf("booked %+v, want one run", b.booked)
				}
				if u := b.booked[0]; u.InputTokens != 7 || u.OutputTokens != 3 || u.CostUSD != 0.5 || u.SubAgent != activity || u.Sandbox != harness.Claude || u.Timestamp.IsZero() {
					t.Errorf("booked %+v", u)
				}
			})
		}
	}
}

// TestEdge_AtWork checks that each agent is on the list while it works, with what it works at,
// and not afterwards.
func TestEdge_AtWork(t *testing.T) {
	t.Parallel()
	calls := append(slices.Clone(oneShots), oneShot{"title of a task", true, func(b *bench) (string, error) {
		b.GenerateTitle(b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{}).ID, request)
		return "", nil
	}})
	want := map[string]string{
		"commit message": "chat chat-1 commit_message", "session title": "chat chat-1 title", "answer": "note note-1 note",
		"drift": "task T spec-check", "account check": "account claude ", "title of a task": "task T title",
	}
	for _, tc := range calls {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			slow := says(answer(tc.name, "fine"))
			slow.Hold = true
			b := newBench(t, nil, always(slow))
			changed, stop := b.AtWork().Watch()
			defer stop()
			ended := make(chan struct{})
			go func() {
				defer close(ended)
				_, _ = tc.call(b) // whether it answers is for the other tests
			}()
			<-changed
			var at []string
			for _, a := range b.AtWork().In("w") {
				id := a.ID
				if a.Kind == atwork.Task && id == b.onlyTask().ID.String() {
					id = "T"
				}
				at = append(at, string(a.Kind)+" "+id+" "+string(a.Activity))
			}
			if !slices.Equal(at, []string{want[tc.name]}) {
				t.Errorf("at work: %q, want %q", at, want[tc.name])
			}
			b.release()
			<-ended
			if left := b.AtWork().In("w"); len(left) != 0 {
				t.Errorf("afterwards: %+v", left)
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
			if v, err := b.AssessDrift(context.Background(), spec.DriftTestInput{Task: b.finished(), SpecBody: request, Diff: diff}); err != nil || v.Summary != "it fits" {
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

// TestEdge_Answer checks that an agent which only answers has no tools and nothing around
// it, and that its folder does not stay.
func TestEdge_Answer(t *testing.T) {
	t.Parallel()
	b := newBench(t, nil, always(says("fine"), reply{Stderr: "rate limit exceeded", Exit: 1}))
	if got, err := b.Answer(context.Background(), aboutNote(b, request)); err != nil || got != "fine" {
		t.Errorf("answer = %q, %v", got, err)
	}
	l := b.launches()[0]
	if k := slices.Index(l.Args, "--tools"); k < 0 || l.Args[k+1] != "" || l.Input != request {
		t.Errorf("ran with %q and %q, want no tools and the prompt as input", l.Args, l.Input)
	}
	if _, err := os.Stat(l.Dir); !l.Empty || !os.IsNotExist(err) {
		t.Errorf("ran in %q, empty = %v, afterwards %v; want an empty folder that is gone", l.Dir, l.Empty, err)
	}
	if _, err := b.Answer(context.Background(), aboutNote(b, request)); !errors.Is(err, runner.ErrLimit) {
		t.Errorf("at the limit: %v", err)
	}
}

// TestEdge_AnswerOfSecondAccount checks that a second opinion comes from the account that
// takes over, and from the usual one where there is no other.
func TestEdge_AnswerOfSecondAccount(t *testing.T) {
	t.Parallel()
	b := newBench(t, nil, always(codexSays("from codex")))
	turn := aboutNote(b, request)
	turn.Second = true
	if got, err := b.Answer(t.Context(), turn); err != nil || got != "from codex" || b.harnesses() != "codex" {
		t.Errorf("got %q, %v on %q, want codex alone", got, err, b.harnesses())
	}
	b = newBench(t, nil, always(says("from claude")), func(c *runner.RunnerConfig) { delete(c.Binaries, harness.Codex) })
	if got, err := b.Answer(t.Context(), turn); err != nil || got != "from claude" {
		t.Errorf("without another account: %q, %v", got, err)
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
	if got, err := b.GenerateAgentSessionTitle(context.Background(), runner.Job{}, " \n"); got != "" || err != nil || len(b.launches()) != 0 {
		t.Errorf("blank message: got %q, %v after %d launches, want nothing", got, err, len(b.launches()))
	}
	got, err := b.GenerateAgentSessionTitle(context.Background(), runner.Job{At: aChat, Book: b.book}, "the login is broken")
	if err != nil || got != "Fix the login" {
		t.Fatalf("got %q, %v, want the bare title", got, err)
	}
	if args := strings.Join(b.launches()[0].Args, " "); b.harnesses() != "codex" || !strings.Contains(args, "small-model") {
		t.Errorf("ran %q with %q, want codex with small-model", b.harnesses(), args)
	}
}

// TestEdge_AccountCheck checks that an agent of the account is started with the binary of the
// runner and the settings that are passed, and that the verdict is read from its
// answer. Nothing takes over for an account at its limit, since that one is asked about.
func TestEdge_AccountCheck(t *testing.T) {
	t.Parallel()
	b := newBench(t, nil, always(codexSays("PASS")), withEnv(t, "CODEX_DEFAULT_MODEL=saved-model"))
	file := filepath.Join(t.TempDir(), "test.env")
	writeFile(t, file, strings.ReplaceAll(readFile(b.cfg.EnvFile), "saved-model", "tried-model"))
	tried, err := envconfig.With(file, envconfig.Updates{OpenAIAPIKey: new("tried-key")})
	if err != nil {
		t.Fatal(err)
	}
	got, err := b.CheckAccount(context.Background(), account.OpenAI, tried, "Reply with PASS.")
	if err != nil || got != (runner.AccountCheck{Answer: "PASS", Verdict: hooks.Passed}) {
		t.Fatalf("got %+v, %v, want a pass", got, err)
	}
	if args := strings.Join(b.launches()[0].Args, " "); b.harnesses() != "codex" || !strings.Contains(args, "tried-model") {
		t.Errorf("ran %q with %q, want codex with tried-model", b.harnesses(), args)
	}

	b.follow(always(ends("rate limit exceeded", "", true)))
	if _, err := b.CheckAccount(context.Background(), account.Claude, tried, "Reply with PASS."); err == nil || !strings.Contains(err.Error(), "rate limit") {
		t.Errorf("an account at its limit: %v", err)
	}
	if got := b.harnesses(); got != "codex claude" {
		t.Errorf("ran %q, want claude alone the second time", got)
	}
}

// TestEdge_ModelsOfAccounts checks that an agent is started with a model of its own
// account: the default of Claude means nothing to Grok Build or to the programs of the others,
// which choose their model themselves.
func TestEdge_ModelsOfAccounts(t *testing.T) {
	t.Parallel()
	models := []string{"CLAUDE_DEFAULT_MODEL=claude-default", "CODEX_DEFAULT_MODEL=codex-default"}
	for account, want := range map[account.ID][2]string{
		account.Claude: {"claude claude-default", "claude claude-default"},
		account.OpenAI: {"codex codex-default", "codex codex-default"},
		account.Grok:   {"grok ", "grok "},
		account.Others: {"opencode ", "opencode "},
	} {
		t.Run(string(account), func(t *testing.T) {
			t.Parallel()
			b := newBench(t, nil, always(says("PASS"), says("A title")), withEnv(t, append(models, "WALLFACER_SMALL_MODEL="+string(account))...),
				func(c *runner.RunnerConfig) {
					for _, id := range []harness.ID{harness.Grok, harness.OpenCode} {
						c.Binaries[id] = c.Binaries[harness.Claude]
					}
				})
			// Only the command lines matter, so the answers may be unreadable.
			_, _ = b.CheckAccount(context.Background(), account, b.saved(), "Reply with PASS.")
			_, _ = b.GenerateAgentSessionTitle(context.Background(), runner.Job{At: aChat, Book: b.book}, "the login is broken")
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
