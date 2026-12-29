// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
)

// taskRules answers the oversight agent and gives the task's own agent the
// replies in order.
func taskRules(replies ...reply) []rule {
	return []rule{
		{Match: oversightPrompt, Replies: []reply{oversightReply, oversightReply}},
		{Match: "", Replies: replies},
	}
}

// taskLaunches returns the launches of the task's own agent.
func (b *bench) taskLaunches() []launch {
	b.t.Helper()
	var out []launch
	for _, l := range b.launches() {
		if !strings.Contains(strings.Join(l.Args, " ")+l.Input, oversightPrompt) {
			out = append(out, l)
		}
	}
	return out
}

// TestEdge_FinishedTurnWaitsForReview checks an ordinary turn: the agent works
// in a worktree on a branch of its own, the task waits with the answer, the
// session, the usage and a summary, and the user's checkout is unchanged.
func TestEdge_FinishedTurnWaitsForReview(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	work := says("all done")
	work.Files, work.Stderr = map[string]string{"work.txt": "new"}, "a warning"
	b := newBench(t, []string{repo}, taskRules(work))
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{}))

	if task.Status != store.TaskStatusWaiting || text(task.Result) != "all done" || text(task.SessionID) != "s1" || task.Turns != 1 {
		t.Errorf("status %s, result %q, session %q, turn %d, want the finished first turn", task.Status, text(task.Result), text(task.SessionID), task.Turns)
	}
	wt := task.WorktreePaths[repo]
	if got := readFile(filepath.Join(wt, "work.txt")); got != "new" || exists(filepath.Join(repo, "work.txt")) {
		t.Errorf("the worktree holds %q, the checkout has the file: %v", got, exists(filepath.Join(repo, "work.txt")))
	}
	if got := git(t, wt, "branch", "--show-current"); got != task.BranchName {
		t.Errorf("branch = %q, want %q", got, task.BranchName)
	}
	usages, err := b.store.GetTurnUsages(task.ID)
	if err != nil || len(usages) == 0 || usages[0].InputTokens != 7 || usages[0].CostUSD != 0.5 {
		t.Errorf("usage of the turns = %+v, %v, want 7 input tokens for half a dollar", usages, err)
	}
	if o, err := b.store.GetOversight(task.ID); err != nil || o.Status != store.OversightStatusReady || len(o.Phases) != 1 || o.Phases[0].Title != "Did the work" {
		t.Errorf("summary = %+v, %v, want the agent's one phase", o, err)
	}
	if got := b.events(task, store.EventTypeSystem); !strings.Contains(got, "turn-0001.stderr.txt") {
		t.Errorf("events = %s, want the stderr file named", got)
	}
}

// TestEdge_HowATurnEnds checks what follows from the way a turn ends: how the
// task stands, how often the agent ran, and what the last launch was told.
func TestEdge_HowATurnEnds(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		opts     store.TaskCreateOptions
		session  string
		model    string // the task's own model
		replies  []reply
		status   store.TaskStatus
		category store.FailureCategory
		launches string
		last     string // part of the last command line
		event    string
	}{
		{
			name: "question to the user", replies: []reply{ends("which one?", "", false)},
			status: store.TaskStatusWaiting, launches: "claude",
		},
		{
			name: "cut off, then finished", replies: []reply{ends("part", "max_tokens", false), says("done")},
			status: store.TaskStatusWaiting, launches: "claude claude", last: "--resume s1",
		},
		{
			name: "lost session", session: "old", replies: []reply{ends("No conversation found", "", true), says("done")},
			status: store.TaskStatusWaiting, launches: "claude claude", last: "-p do the work", event: "A new one was started",
		},
		{
			name: "no answer to a resume", session: "old", replies: []reply{{}, says("done")},
			status: store.TaskStatusWaiting, launches: "claude claude", last: "-p do the work", event: "A new one was started",
		},
		{
			name: "crash on the way", replies: []reply{{Stdout: started, Stderr: "segfault", Exit: 3}},
			status: store.TaskStatusFailed, category: store.FailureCategoryContainerCrash, launches: "claude", event: "segfault",
		},
		{
			name: "limit after a cut", replies: []reply{ends("part", "max_tokens", false), ends("rate limit exceeded", "", true), codexSays("done")},
			status: store.TaskStatusWaiting, launches: "claude claude codex", last: "do the work",
		},
		{
			name: "limit of a model of its own", model: "claude-large",
			replies: []reply{ends("rate limit exceeded", "", true), codexSays("done")},
			status:  store.TaskStatusWaiting, launches: "claude codex", last: "--model codex-own",
		},
		{
			name: "answer with an exit code", replies: []reply{{Stdout: says("done").Stdout, Exit: 1}},
			status: store.TaskStatusWaiting, launches: "claude",
		},
		{
			name: "limit on stderr", replies: []reply{{Stderr: "rate limit exceeded", Exit: 1}, codexSays("done")},
			status: store.TaskStatusWaiting, launches: "claude codex", event: "OpenAI continues",
		},
		{
			name: "limit in the result", replies: []reply{ends("rate limit exceeded", "", true), codexSays("done")},
			status: store.TaskStatusWaiting, launches: "claude codex", event: "OpenAI continues",
		},
		{
			name: "cut off beyond its cost", opts: store.TaskCreateOptions{Budget: store.Budget{CostUSD: 0.1}},
			replies: []reply{ends("part", "max_tokens", false), says("done")}, status: store.TaskStatusWaiting, launches: "claude claude",
		},
		{
			name: "cut off beyond its tokens", opts: store.TaskCreateOptions{Budget: store.Budget{Tokens: 5}},
			replies: []reply{ends("part", "max_tokens", false), says("done")}, status: store.TaskStatusWaiting, launches: "claude claude",
		},
		{
			name: "agent error", replies: []reply{ends("broken", "end_turn", true)},
			status: store.TaskStatusFailed, category: store.FailureCategoryAgentError, launches: "claude",
		},
		{
			name: "no output", replies: []reply{{}},
			status: store.TaskStatusFailed, category: store.FailureCategoryContainerCrash, launches: "claude",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			b := newBench(t, []string{t.TempDir()}, taskRules(tc.replies...), withEnv(t, "CODEX_DEFAULT_MODEL=codex-own"))
			var stopped []string
			b.SetStopReasonHandler(func(_ uuid.UUID, reason string) { stopped = append(stopped, reason) })
			tc.opts.ModelOverride = tc.model
			task := b.addTask(store.TaskStatusInProgress, tc.opts)
			if err := b.store.UpdateTaskSession(t.Context(), task.ID, tc.session, 0); err != nil {
				t.Fatal(err)
			}
			task = b.run(task)

			if task.Status != tc.status {
				t.Fatalf("status = %s, want %s; result %q", task.Status, tc.status, text(task.Result))
			}
			if task.FailureCategory != tc.category {
				t.Errorf("category = %q, want %q", task.FailureCategory, tc.category)
			}
			ran := b.taskLaunches()
			var ids []string
			for _, l := range ran {
				ids = append(ids, l.Harness)
			}
			if got := strings.Join(ids, " "); got != tc.launches {
				t.Fatalf("launched %q, want %q", got, tc.launches)
			}
			last := strings.Join(ran[len(ran)-1].Args, " ")
			if !strings.Contains(last, tc.last) || (tc.session != "" && strings.Contains(last, "--resume")) {
				t.Errorf("last command line = %q, want %q", last, tc.last)
			}
			if got := b.events(task, store.EventTypeSystem) + b.events(task, store.EventTypeError); !strings.Contains(got, tc.event) {
				t.Errorf("events = %s, want %q", got, tc.event)
			}
			if tc.name == "cut off, then finished" && strings.Join(stopped, " ") != "max_tokens" {
				t.Errorf("reported stop reasons %q, want max_tokens once", stopped)
			}
		})
	}
}

// TestEdge_CrashIsOnRecord checks that the exit code and the error output of a
// crashed agent are in the task's error event, and that what it printed before
// is kept.
func TestEdge_CrashIsOnRecord(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{t.TempDir()}, taskRules(reply{Stdout: started, Stderr: "segfault", Exit: 3}))
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{}))
	const want = `{"detail":"segfault","error":"The agent exited with code 3."}` + "\n"
	if got := b.events(task, store.EventTypeError); got != want {
		t.Errorf("error events = %s, want %s", got, want)
	}
	if out, err := b.store.ReadBlob(task.ID, "outputs/turn-0001.json"); err != nil || string(out) != started {
		t.Errorf("output of the turn = %q, %v, want what the agent printed", out, err)
	}
}

// TestEdge_TestRunKeepsTheWork checks a verification: its verdict is stored,
// also when the budget is used up, and the answer and the session of
// the implementation stay, also when the verification itself fails. The task
// waits in every case. A verification that gave no answer has no verdict, and
// feedback for the implementation comes only from one that found something.
func TestEdge_TestRunKeepsTheWork(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		reply    reply
		next     reply // of an agent that was cut off
		verdict  string
		feedback string // empty: none
		event    string // among the errors
	}{
		{name: "pass", reply: says("all good\n\n**PASS**"), verdict: "pass"},
		{name: "fail", reply: says("the sum is wrong\n\n**FAIL**"), verdict: "fail", feedback: "the sum is wrong"},
		{name: "no verdict counts as a failure", reply: says("I looked at it"), verdict: "fail", feedback: "I looked at it"},
		{name: "cut off", reply: ends("half", "max_tokens", false), next: says("**PASS**"), verdict: "pass"},
		{name: "crash", reply: reply{Stdout: started, Stderr: "segfault", Exit: 3}, verdict: "unknown", event: "segfault"},
		{name: "agent error", reply: ends("not signed in", "", true), verdict: "unknown", event: "not signed in"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			b := newBench(t, []string{t.TempDir()}, taskRules(tc.reply, tc.next))
			task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Budget: store.Budget{CostUSD: 0.001}})
			if err := b.store.UpdateTaskResult(ctx, task.ID, "implemented", "impl-session", "end_turn", 0); err != nil {
				t.Fatal(err)
			}
			if err := b.store.UpdateTaskTestRun(ctx, task.ID, true, ""); err != nil {
				t.Fatal(err)
			}
			task = b.test(task, "verify it")
			if task.Status != store.TaskStatusWaiting || task.IsTestRun || task.LastTestResult != tc.verdict {
				t.Errorf("status %s, still testing %v, verdict %q, want %q", task.Status, task.IsTestRun, task.LastTestResult, tc.verdict)
			}
			if text(task.Result) != "implemented" || text(task.SessionID) != "impl-session" {
				t.Errorf("result %q, session %q, want the implementation's", text(task.Result), text(task.SessionID))
			}
			got := ""
			for _, m := range task.Inbox {
				got += string(m.About) + ": " + m.Text
			}
			if !strings.Contains(got, tc.feedback) || tc.feedback == "" && got != "" {
				t.Errorf("feedback = %q, want %q", got, tc.feedback)
			}
			if got := b.events(task, store.EventTypeError) + b.events(task, store.EventTypeSystem); !strings.Contains(got, tc.event) {
				t.Errorf("events = %s, want %q", got, tc.event)
			}
			if tc.event != "" {
				return
			}
			if o, err := b.store.GetTestOversight(task.ID); err != nil || o.Status != store.OversightStatusReady {
				t.Errorf("test summary = %+v, %v, want it ready", o, err)
			}
		})
	}
}

// TestEdge_AFailedSmokeCheckSaysWhy checks a test of a task that has no answer
// yet, such as the check of a harness in the settings: there is nothing to
// review, so the task fails, once, and the failure is its result.
func TestEdge_AFailedSmokeCheckSaysWhy(t *testing.T) {
	t.Parallel()
	for why, r := range map[string]reply{"not signed in": ends("not signed in", "", true), "segfault": {Stderr: "segfault", Exit: 3}} {
		t.Run(why, func(t *testing.T) {
			t.Parallel()
			b := newBench(t, []string{t.TempDir()}, taskRules(r))
			task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{})
			if err := b.store.UpdateTaskTestRun(t.Context(), task.ID, true, ""); err != nil {
				t.Fatal(err)
			}
			task = b.test(task, "say PASS")
			if task.Status != store.TaskStatusFailed || !strings.Contains(text(task.Result), why) || task.IsTestRun || task.LastTestResult != "" {
				t.Errorf("status %s, result %q, still testing %v, verdict %q, want it failed with the reason", task.Status, text(task.Result), task.IsTestRun, task.LastTestResult)
			}
		})
	}
}

// TestEdge_StopARunningTask checks a task that is cancelled while its agent
// runs: until then the agent is listed and its output can be read, afterwards
// it is gone and the task stays cancelled.
func TestEdge_StopARunningTask(t *testing.T) {
	t.Parallel()
	held := reply{Hold: true, Stdout: `{"type":"system","session_id":"s1"}` + "\n"}
	b := newBench(t, []string{t.TempDir()}, taskRules(held))
	task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{})
	if b.TaskLogReader(task.ID) != nil {
		t.Error("there is a live log before the task runs")
	}
	b.StopAgents(task.ID) // Nothing runs yet, so nothing happens.
	b.RunBackground(task.ID)
	runner.WaitUntil(t, "the agent runs", func() bool { return len(b.running()) == 1 && b.TaskLogReader(task.ID) != nil })
	if got := b.running()[0].TaskID; got != task.ID.String() {
		t.Errorf("listed for task %q, want %s", got, task.ID)
	}
	if got := strings.Join(b.PendingGoroutines(), " "); !strings.Contains(got, task.ID.String()[:8]) {
		t.Errorf("pending work = %q, want the task", got)
	}
	log, seen := b.TaskLogReader(task.ID), ""
	for !strings.Contains(seen, "\n") {
		chunk, err := log.ReadChunk(context.Background())
		if err != nil {
			t.Fatalf("live log after %q: %v", seen, err)
		}
		seen += string(chunk)
	}
	if seen != held.Stdout {
		t.Errorf("live log = %q, want the agent's output", seen)
	}
	if err := b.store.CancelTask(context.Background(), task.ID); err != nil {
		t.Fatal(err)
	}
	runner.WaitUntil(t, "the agent is stopped", func() bool {
		b.StopAgents(task.ID)
		return len(b.running()) == 0
	})
	b.settle()
	if got := b.task(task); got.Status != store.TaskStatusCancelled {
		t.Errorf("status = %s, want cancelled", got.Status)
	}
}

// TestEdge_StopAWaitingTask checks a task that is cancelled while it waits for
// a free place: its agent never starts.
func TestEdge_StopAWaitingTask(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{t.TempDir()}, taskRules(reply{Hold: true}, says("too late")), func(c *runner.RunnerConfig) { c.MaxAgents = 1 })
	first, second := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{}), b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{})
	b.RunBackground(first.ID)
	runner.WaitUntil(t, "the first agent runs", func() bool { return len(b.running()) == 1 })
	b.RunBackground(second.ID)
	runner.WaitUntil(t, "the second task waits", func() bool { return b.TaskLogReader(second.ID) != nil })
	if err := b.store.CancelTask(context.Background(), second.ID); err != nil {
		t.Fatal(err)
	}
	b.StopAgents(second.ID)
	b.release()
	b.settle()
	if n := len(b.taskLaunches()); n != 1 {
		t.Errorf("launched %d agents, want the first alone", n)
	}
	if got := b.task(second); got.Status != store.TaskStatusCancelled {
		t.Errorf("status = %s, want cancelled", got.Status)
	}
}

// TestEdge_LaunchFailuresOpenTheBreaker checks that launches that fail again
// and again stop further launches until some time has passed.
func TestEdge_LaunchFailuresOpenTheBreaker(t *testing.T) {
	t.Setenv("WALLFACER_CONTAINER_CB_THRESHOLD", "2")
	b := newBench(t, []string{t.TempDir()}, nil, func(c *runner.RunnerConfig) {
		c.Binaries = harness.Binaries{harness.Claude: filepath.Join(c.TmpDir, "gone")}
	})
	fail := func() string {
		return text(b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{})).Result)
	}
	if !b.LaunchBreakerAllow() || b.LaunchBreakerState() != "closed" {
		t.Error("the breaker is open before the first launch")
	}
	for n := range 2 {
		if got := b.LaunchBreakerFailures(); got != n {
			t.Errorf("failures = %d, want %d", got, n)
		}
		if got := fail(); !strings.Contains(got, "Claude Code is not at ") {
			t.Fatalf("result = %q, want the failed launch", got)
		}
	}
	if b.LaunchBreakerAllow() || !b.LaunchBreakerOpen() || b.LaunchBreakerState() != "open" {
		t.Errorf("breaker = %s, want it open after two failures", b.LaunchBreakerState())
	}
	if got := fail(); !strings.Contains(got, "circuit breaker open") {
		t.Errorf("result = %q, want the refused launch", got)
	}
}

// TestEdge_InProcessTaskNeedsACredential checks that a task for the harness
// that runs inside wallfacer fails with a sentence that says what is missing when
// the env file holds no key.
func TestEdge_InProcessTaskNeedsACredential(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, nil, withEnv(t, "WALLFACER_MAX_PARALLEL=1"))
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Sandbox: harness.Topos}))
	if task.Status != store.TaskStatusFailed || task.FailureCategory != store.FailureCategoryModelCredential || text(task.Result) != harness.ToposCredentialRequired {
		t.Errorf("status %s, category %q, result %q, want the missing credential", task.Status, task.FailureCategory, text(task.Result))
	}
}

// TestEdge_TitleOfATask checks that a title is stored with its usage, that a
// task with a title keeps it, and that a failed agent leaves the task untitled.
func TestEdge_TitleOfATask(t *testing.T) {
	t.Parallel()
	b := newBench(t, nil, []rule{{Match: titlePrompt, Replies: []reply{says(" Fix the sum "), {Exit: 1}}}})
	first, second := b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{}), b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{})
	title := func(task *store.Task) *store.Task {
		b.GenerateTitleBackground(task.ID, "fix the sum")
		b.settle()
		return b.task(task)
	}
	for range 2 {
		if got := title(first); got.Title != "Fix the sum" || got.Usage.InputTokens != 7 {
			t.Errorf("title %q for %d tokens, want one agent's title", got.Title, got.Usage.InputTokens)
		}
	}
	if got := title(second); got.Title != "" || got.TitleGenerating {
		t.Errorf("title %q, still generating: %v, want neither", got.Title, got.TitleGenerating)
	}
	if n := len(b.launches()); n != 2 {
		t.Errorf("launched %d agents, want one for each untitled task", n)
	}
}

// TestEdge_SummaryThatFails checks the summary of a task without any turn and
// of one whose summary agent answers with something else.
func TestEdge_SummaryThatFails(t *testing.T) {
	t.Parallel()
	b := newBench(t, nil, always(says("no summary here")))
	task := b.addTask(store.TaskStatusWaiting, store.TaskCreateOptions{})
	check := func(want string) {
		t.Helper()
		b.GenerateOversight(task.ID)
		if o, err := b.store.GetOversight(task.ID); err != nil || o.Status != store.OversightStatusFailed || !strings.Contains(o.Error, want) {
			t.Errorf("summary = %+v, %v, want a failure with %q", o, err, want)
		}
	}
	check("no agent activity")
	if err := b.store.SaveTurnOutput(context.Background(), task.ID, 1, store.TurnOutput{Events: []byte(`{"kind":"assistant","text":"done"}`)}); err != nil {
		t.Fatal(err)
	}
	check("oversight agent")
}

// TestEdge_ShutdownStopsAgents checks that a runner that shuts down does not
// wait for an agent to finish by itself, and starts no task afterwards.
func TestEdge_ShutdownStopsAgents(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{t.TempDir()}, taskRules(reply{Hold: true}))
	task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{})
	b.RunBackground(task.ID)
	runner.WaitUntil(t, "the agent runs", func() bool { return len(b.running()) == 1 })
	done := make(chan struct{})
	go func() {
		defer close(done)
		b.Shutdown()
	}()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("the shutdown waits for the agent")
	}
	if b.ShutdownCtx().Err() == nil || len(b.running()) != 0 {
		t.Errorf("after the shutdown: context %v, running %v", b.ShutdownCtx().Err(), b.running())
	}
	// The next start hands the task to its user; the agent did not fail.
	if got := b.task(task); got.Status != store.TaskStatusInProgress || got.FailureCategory != "" {
		t.Errorf("status %s, failure %q, want the task left for the next start", got.Status, got.FailureCategory)
	}
	b.RunBackground(task.ID)
	b.settle()
	if n := len(b.launches()); n > 1 {
		t.Errorf("launched %d agents, want none after the shutdown", n)
	}
}

// A task that was cancelled or deleted while its agent worked gets no further
// turn, also when nothing stopped the agent.
func TestRun_EndsWithItsTask(t *testing.T) {
	t.Parallel()
	for name, end := range map[string]func(*store.Store, uuid.UUID) error{
		"cancelled": func(s *store.Store, id uuid.UUID) error { return s.CancelTask(context.Background(), id) },
		"deleted":   func(s *store.Store, id uuid.UUID) error { return s.DeleteTask(context.Background(), id, "") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			first := ends("part", "max_tokens", false)
			first.Hold = true
			b := newBench(t, []string{t.TempDir()}, taskRules(first, says("too late")))
			task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{})
			b.RunBackground(task.ID)
			runner.WaitUntil(t, "the agent works", func() bool { return len(b.taskLaunches()) == 1 })
			if err := end(b.store, task.ID); err != nil {
				t.Fatal(err)
			}
			b.release()
			b.settle()
			if n := len(b.taskLaunches()); n != 1 {
				t.Errorf("%d agents worked on the task, want the first alone", n)
			}
		})
	}
}

// TestEdge_WhatAnAgentDoesWhileItWorks checks what a page shows of an agent that still works: the
// steps in the words that all harnesses have in common, and nothing once it has ended.
func TestEdge_WhatAnAgentDoesWhileItWorks(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, taskRules(held(reply{Stdout: started + asked})))
	task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{})
	b.RunBackground(task.ID)
	runner.WaitUntil(t, "the agent works", func() bool { return len(b.running()) == 1 && b.TaskEventsReader(task.ID) != nil })
	events, seen := b.TaskEventsReader(task.ID), []byte(nil)
	says := func(e harness.Event) bool { return e.Text == "Let me look." }
	for !slices.ContainsFunc(slices.Collect(harness.ReadEvents(seen)), says) {
		chunk, err := events.ReadChunk(t.Context())
		if err != nil {
			t.Fatalf("after %q: %v", seen, err)
		}
		seen = append(seen, chunk...)
	}
	b.release()
	b.settle()
	if b.TaskEventsReader(task.ID) != nil {
		t.Error("there is something to read after the agent has ended")
	}
}

// TestEdge_AFreshStart has a person try a task again, with the session of its agent or without:
// a new one does not know what the last one tried.
func TestEdge_AFreshStart(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, taskRules(says("first"), says("again")))
	for _, fresh := range []bool{true, false} {
		b.follow(taskRules(says("first"), says("again")))
		task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{}))
		if err := b.store.UpdateTaskStatus(t.Context(), task.ID, store.TaskStatusCancelled); err != nil {
			t.Fatal(err)
		}
		if err := b.store.ResetTaskForRetry(t.Context(), task.ID, "do the work", fresh); err != nil {
			t.Fatal(err)
		}
		b.again(task)
		b.run(task)
		all := b.taskLaunches()
		if resumes := slices.Contains(all[len(all)-1].Args, "--resume"); resumes == fresh {
			t.Errorf("fresh %v: the agent goes on with the session: %v", fresh, resumes)
		}
	}
}
