// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

func newAgentTestRunner(t *testing.T) (*Runner, *MockSandboxBackend, *store.Store) {
	t.Helper()
	dir := t.TempDir()
	s, err := storetest.NewFileStore(t, dir)
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	t.Cleanup(func() { s.Close() })

	backend := &MockSandboxBackend{}
	r := NewRunner(s, RunnerConfig{AgentsDir: t.TempDir(), FlowsDir: t.TempDir()})
	t.Cleanup(r.Shutdown)
	r.backend = backend
	return r, backend, s
}

const happyHeadlessStdout = `{"type":"result","subtype":"success","is_error":false,"result":"hello world","session_id":"s-1","stop_reason":"end_turn","total_cost_usd":0.01,"usage":{"input_tokens":10,"output_tokens":5}}
`

const tokenLimitStdout = `{"type":"result","subtype":"error","is_error":true,"result":"rate limit exceeded","session_id":"s-1","stop_reason":"","total_cost_usd":0,"usage":{"input_tokens":0,"output_tokens":0}}
`

func TestRunAgent_AgentNameHasUUIDSuffix(t *testing.T) {
	t.Parallel()
	r, backend, _ := newAgentTestRunner(t)
	backend.responses = []LaunchResponse{{Stdout: []byte(happyHeadlessStdout)}}

	role := agents.Role{Slug: "t-title"}
	res, err := r.runAgent(context.Background(), role, nil, "hi", runAgentOpts{})
	if err != nil {
		t.Fatalf("runAgent: %v", err)
	}
	if res.Output == nil || res.Output.Result != "hello world" {
		t.Fatalf("parsed output mismatch: %+v", res.Output)
	}

	calls := backend.launched()
	if len(calls) != 1 {
		t.Fatalf("expected 1 Launch call, got %d", len(calls))
	}
	re := regexp.MustCompile(`^wallfacer-t-title-[0-9a-f]{8}$`)
	if !re.MatchString(calls[0].Name) {
		t.Fatalf("agent name = %q, want wallfacer-t-title-<uuid8>", calls[0].Name)
	}
}

func TestRunAgent_HeadlessHappyPath(t *testing.T) {
	t.Parallel()
	r, backend, s := newAgentTestRunner(t)
	backend.responses = []LaunchResponse{{Stdout: []byte(happyHeadlessStdout)}}

	task, err := s.CreateTaskWithOptions(context.Background(), store.TaskCreateOptions{
		Prompt: "write a title please", Timeout: 10,
	})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	role := agents.Role{Slug: "t-happy"}
	res, err := r.runAgent(
		context.Background(),
		role,
		task,
		"prompt body",
		runAgentOpts{},
	)
	if err != nil {
		t.Fatalf("runAgent: %v", err)
	}
	if res.Parsed != "hello world" {
		t.Errorf("Parsed = %v, want 'hello world'", res.Parsed)
	}
	if res.Output.SessionID != "s-1" {
		t.Errorf("SessionID = %q, want s-1", res.Output.SessionID)
	}
	if res.Output.ActualSandbox != harness.Claude {
		t.Errorf("ActualSandbox = %q, want claude", res.Output.ActualSandbox)
	}

	records, err := s.GetTurnUsages(task.ID)
	if err != nil {
		t.Fatalf("GetTurnUsages: %v", err)
	}
	if len(records) != 1 || records[0].SubAgent != activityImplementation {
		t.Errorf("turn usage not attributed correctly: %+v", records)
	}
}

// TestRunAgent_HarnessPinOverridesTaskSandbox verifies that an
// agent descriptor with an explicit Harness pin reaches that
// harness even when the task itself picks the other one. This is
// the contract user-authored clones rely on: pinning the role to
// "codex" should route there regardless of task / env settings.
func TestRunAgent_HarnessPinOverridesTaskSandbox(t *testing.T) {
	t.Parallel()
	r, backend, s := newAgentTestRunner(t)
	backend.responses = []LaunchResponse{{Stdout: []byte(happyHeadlessStdout)}}

	// Task pins itself to Claude; the agent role pins itself to Codex.
	// The role pin must win.
	task, err := s.CreateTaskWithOptions(context.Background(), store.TaskCreateOptions{
		Prompt: "harness pin", Timeout: 10, Sandbox: harness.Claude,
	})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	role := agents.Role{Slug: "t-harness-pin"}
	role.Harness = "codex"

	res, err := r.runAgent(context.Background(), role, task, "hi", runAgentOpts{})
	if err != nil {
		t.Fatalf("runAgent: %v", err)
	}
	if res.Output.ActualSandbox != harness.Codex {
		t.Errorf("harness = %q, want codex (role.Harness pin)", res.Output.ActualSandbox)
	}
}

// TestRunAgent_PromptTmplPrepend verifies a user-authored agent
// with a non-empty PromptTmpl prepends that body to the caller's
// prompt before handing it to the agent CLI. Built-in roles
// leave PromptTmpl empty, so the default path is unaffected.
func TestRunAgent_PromptTmplPrepend(t *testing.T) {
	t.Parallel()
	r, backend, _ := newAgentTestRunner(t)
	backend.responses = []LaunchResponse{{Stdout: []byte(happyHeadlessStdout)}}

	role := agents.Role{Slug: "t-tmpl"}
	role.PromptTmpl = "You are a terse reviewer.\nReply in bullet points."

	_, err := r.runAgent(
		context.Background(),
		role,
		nil,
		"review this diff",
		runAgentOpts{},
	)
	if err != nil {
		t.Fatalf("runAgent: %v", err)
	}
	calls := backend.launched()
	if len(calls) != 1 {
		t.Fatalf("expected 1 Launch call, got %d", len(calls))
	}
	prompt := calls[0].Prompt
	// The preamble must reach the agent verbatim, separated
	// from the user prompt by a blank line.
	want := "You are a terse reviewer.\nReply in bullet points.\n\nreview this diff"
	if !strings.Contains(prompt, want) {
		t.Errorf("expected prepended preamble + prompt;\nwant substring: %q\ngot: %q", want, prompt)
	}
}

// TestRunAgent_PromptTmplEmptyUnchanged confirms that without a
// PromptTmpl the prompt reaches the CLI verbatim, matching
// pre-change behavior.
func TestRunAgent_PromptTmplEmptyUnchanged(t *testing.T) {
	t.Parallel()
	r, backend, _ := newAgentTestRunner(t)
	backend.responses = []LaunchResponse{{Stdout: []byte(happyHeadlessStdout)}}

	role := agents.Role{Slug: "t-tmpl-empty"}
	// role.PromptTmpl left empty.
	_, err := r.runAgent(
		context.Background(),
		role,
		nil,
		"plain prompt",
		runAgentOpts{},
	)
	if err != nil {
		t.Fatalf("runAgent: %v", err)
	}
	calls := backend.launched()
	prompt := calls[0].Prompt
	// The prompt should appear as-is with no prepended blank line
	// or preamble marker.
	if strings.Contains(prompt, "\n\nplain prompt") {
		t.Errorf("unexpected preamble separator: %q", prompt)
	}
	if !strings.Contains(prompt, "plain prompt") {
		t.Errorf("prompt missing: %q", prompt)
	}
}

// TestRunAgent_HarnessPinEmptyInherits confirms the default path
// is unchanged: an empty Harness pin lets the 4-tier resolver
// pick the task's sandbox, matching pre-pin behavior.
func TestRunAgent_HarnessPinEmptyInherits(t *testing.T) {
	t.Parallel()
	r, backend, s := newAgentTestRunner(t)
	backend.responses = []LaunchResponse{{Stdout: []byte(happyHeadlessStdout)}}

	task, _ := s.CreateTaskWithOptions(context.Background(), store.TaskCreateOptions{
		Prompt: "inherit", Timeout: 10, Sandbox: harness.Codex,
	})
	role := agents.Role{Slug: "t-harness-empty"}
	// role.Harness left empty → inherit from the task's Sandbox.
	res, err := r.runAgent(context.Background(), role, task, "hi", runAgentOpts{})
	if err != nil {
		t.Fatalf("runAgent: %v", err)
	}
	if res.Output.ActualSandbox != harness.Codex {
		t.Errorf("harness = %q, want codex (task sandbox)", res.Output.ActualSandbox)
	}
}

// withOpenAI has the computer of the runner ready for the models of Claude and of OpenAI.
func withOpenAI(t *testing.T, r *Runner) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	r.binaries, r.envFile = harness.Binaries{harness.Claude: self, harness.Codex: self}, writeEnvFile(t, "OPENAI_API_KEY=key\n")
}

func TestRunAgent_TokenLimitFallback(t *testing.T) {
	t.Parallel()
	r, backend, s := newAgentTestRunner(t)
	withOpenAI(t, r)
	backend.responses = []LaunchResponse{
		{Stdout: []byte(tokenLimitStdout)},
		{Stdout: []byte(happyHeadlessStdout)},
	}

	task, err := s.CreateTaskWithOptions(context.Background(), store.TaskCreateOptions{
		Prompt: "probe", Timeout: 10,
	})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	role := agents.Role{Slug: "t-tok"}
	res, err := r.runAgent(context.Background(), role, task, "p", runAgentOpts{})
	if err != nil {
		t.Fatalf("runAgent: %v", err)
	}
	if res.Output.IsError {
		t.Errorf("expected final result to be non-error after fallback; got IsError=true")
	}
	if n := len(backend.launched()); n != 2 {
		t.Errorf("expected 2 Launch calls (primary + fallback), got %d", n)
	}
}

func TestRunAgent_LaunchErrorNoFallbackOnNonTokenLimit(t *testing.T) {
	t.Parallel()
	r, backend, _ := newAgentTestRunner(t)
	backend.responses = []LaunchResponse{
		{Err: errors.New("some unrelated failure")},
	}
	role := agents.Role{Slug: "t-err"}
	_, err := r.runAgent(context.Background(), role, nil, "p", runAgentOpts{})
	if err == nil {
		t.Fatal("expected launch failure to surface")
	}
	if n := len(backend.launched()); n != 1 {
		t.Errorf("expected 1 Launch call (no retry for non-token-limit failure), got %d", n)
	}
}
