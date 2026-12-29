// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
)

// ranOn says which harness each agent of the tasks ran on, and with which model.
func (b *bench) ranOn() string {
	var all []string
	for _, l := range b.taskLaunches() {
		on := l.Harness
		if at := slices.Index(l.Args, "--model"); at >= 0 {
			on += " " + l.Args[at+1]
		}
		all = append(all, on)
	}
	return strings.Join(all, ", ")
}

// withSettings replaces the settings while the runner runs, as the console does.
func (b *bench) withSettings(lines ...string) {
	b.t.Helper()
	var kept []string
	for line := range strings.Lines(readFile(b.cfg.EnvFile)) {
		if strings.HasPrefix(line, agentDirVar) || strings.HasPrefix(line, "OPENAI_API_KEY") {
			kept = append(kept, line)
		}
	}
	writeFile(b.t, b.cfg.EnvFile, strings.Join(kept, "")+strings.Join(lines, "\n")+"\n")
}

// TestEdge_WhatATaskRunsOn checks who decides about the agent of a task and that of its
// test: the task and the settings.
func TestEdge_WhatATaskRunsOn(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		settings []string
		task     store.TaskCreateOptions
		want     string
	}{
		"nothing is chosen":                   {want: "claude, claude"},
		"a model of the settings":             {settings: []string{"WALLFACER_MODEL=gpt-5"}, want: "codex gpt-5, codex gpt-5"},
		"a model of the task":                 {settings: []string{"WALLFACER_MODEL=gpt-5"}, task: store.TaskCreateOptions{ModelOverride: "sonnet"}, want: "claude sonnet, claude sonnet"},
		"a model for tests":                   {settings: []string{"WALLFACER_REVIEW_MODEL=openai"}, task: store.TaskCreateOptions{ModelOverride: "sonnet"}, want: "claude sonnet, codex"},
		"a program of the task":               {task: store.TaskCreateOptions{Sandbox: harness.Codex}, want: "codex, codex"},
		"one with another agent for its test": {task: store.TaskCreateOptions{Sandbox: harness.Codex, SandboxByActivity: map[store.SandboxActivity]harness.ID{store.SandboxActivityTesting: harness.Claude}}, want: "codex, claude"},
		"an account of the settings":          {settings: []string{"WALLFACER_MODEL=openai", "CODEX_DEFAULT_MODEL=gpt-5-mini"}, want: "codex gpt-5-mini, codex gpt-5-mini"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newBench(t, []string{t.TempDir()}, nil, withEnv(t, tc.settings...))
			task := b.addTask(store.TaskStatusInProgress, tc.task)
			b.follow(taskRules(b.replyOf(tc.want, 0)))
			task = b.run(task)
			b.follow(always(b.replyOf(tc.want, 1)))
			if err := b.store.UpdateTaskTestRun(t.Context(), task.ID, true, ""); err != nil {
				t.Fatal(err)
			}
			b.test(task, "judge it")
			if got := b.ranOn(); got != tc.want {
				t.Errorf("the task and its test ran on %q, want %q", got, tc.want)
			}
		})
	}
}

// TestEdge_AnAgentHasAModelOfItsOwn checks that an agent of a workflow runs on what its file
// says, whatever the task has, and that the others follow the task.
func TestEdge_AnAgentHasAModelOfItsOwn(t *testing.T) {
	t.Parallel()
	for file, want := range map[string]string{
		"model: gpt-5":                   "claude sonnet, codex gpt-5",
		"harness: codex":                 "claude sonnet, codex",
		"harness: codex\nmodel: gpt-5":   "claude sonnet, codex gpt-5",
		"harness: of a later version":    "claude sonnet, claude sonnet",
		"model: haiku\nharness: unheard": "claude sonnet, claude haiku",
	} {
		t.Run(file, func(t *testing.T) {
			t.Parallel()
			b := newBench(t, []string{t.TempDir()}, nil, func(c *runner.RunnerConfig) {
				crewOf(t, "  - agent_slug: writer\n  - agent_slug: critic\n")(c)
				writeFile(t, filepath.Join(c.AgentsDir, "critic.yaml"), "slug: critic\ntitle: critic\ncapabilities: [workspace.write]\n"+file+"\n")
			})
			b.follow(crewRules(b.replyOf(want, 0), b.replyOf(want, 1)))
			b.run(b.addCrewTask(store.TaskCreateOptions{ModelOverride: "sonnet"}))
			if got := b.ranOn(); got != want {
				t.Errorf("the agents ran on %q, want %q", got, want)
			}
		})
	}
}

// replyOf is an answer in the words of the program that is expected at this place.
func (b *bench) replyOf(want string, at int) reply {
	if strings.HasPrefix(strings.Split(want, ", ")[at], "codex") {
		return codexSays("PASS")
	}
	return says("PASS")
}

// TestEdge_AConversationStaysWhereItIs checks a task that waits while the settings change:
// only the program that had its conversation knows it. Its person can still choose another
// model for it, once it is back in the backlog.
func TestEdge_AConversationStaysWhereItIs(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{t.TempDir()}, taskRules(says("done"), says("done")), withEnv(t, "CLAUDE_DEFAULT_MODEL=opus"))
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{}))

	b.withSettings("CLAUDE_DEFAULT_MODEL=opus", "WALLFACER_MODEL=gpt-5")
	task = b.tell(task, "more")
	if got := b.ranOn(); got != "claude opus, claude opus" {
		t.Fatalf("the task ran on %q, want it to stay", got)
	}
	if last := b.taskLaunches()[1].Args; !slices.Contains(last, "--resume") {
		t.Errorf("the second turn was started with %q, want it to go on", last)
	}

	for _, step := range []error{
		b.store.UpdateTaskStatus(t.Context(), task.ID, store.TaskStatusCancelled),
		b.store.ResetTaskForRetry(t.Context(), task.ID, "do the work", false),
		b.store.EditTask(t.Context(), task.ID, store.TaskEdit{Model: new("openai")}),
		b.store.UpdateTaskStatus(t.Context(), task.ID, store.TaskStatusInProgress),
	} {
		if step != nil {
			t.Fatal(step)
		}
	}
	b.follow(taskRules(codexSays("done")))
	task = b.run(task)
	if got := b.ranOn(); got != "claude opus, claude opus, codex" {
		t.Errorf("the task ran on %q, want its new model", got)
	}
	if env := task.Environment; env == nil || env.Sandbox != harness.Codex || env.Chosen != (harness.Choice{Model: "openai"}) {
		t.Errorf("recorded %+v", env)
	}
}

// TestEdge_NothingRunsAModel checks what a task says on a computer without any program.
func TestEdge_NothingRunsAModel(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{t.TempDir()}, nil, func(c *runner.RunnerConfig) {
		c.Binaries = harness.Binaries{harness.Claude: "/nowhere/claude"} // and no other is in PATH
	})
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{}))
	if task.Status != store.TaskStatusFailed || !strings.Contains(text(task.Result), "/nowhere/claude") {
		t.Errorf("the task is %s with %q", task.Status, text(task.Result))
	}
}

// TestEdge_SmallThingsCostLittle checks how the agents for a title, a summary and a commit
// message are started when nobody has chosen a model for them: on the small model of the
// account, and without any tool when the prompt has all that they need. The description of the
// tools is most of what such an agent would cost.
func TestEdge_SmallThingsCostLittle(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		settings []string
		harness  string
		model    string
		toolless []string // arguments of an agent without tools
	}{
		"claude":              {harness: "claude", model: "haiku", toolless: []string{"--tools", "", "--strict-mcp-config"}},
		"a choice counts":     {settings: []string{"WALLFACER_SMALL_MODEL=sonnet"}, harness: "claude", model: "sonnet", toolless: []string{"--tools", "", "--strict-mcp-config"}},
		"of the same account": {settings: []string{"WALLFACER_MODEL=openai/gpt-5"}, harness: "codex", model: "gpt-6-luna"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ends := func(text string) reply {
				if tc.harness == "codex" {
					return codexSays(text)
				}
				return says(text)
			}
			b := newBench(t, []string{t.TempDir()}, always(ends("Fix the login"), ends("Fix the login"), ends("login: go back")), withEnv(t, tc.settings...))
			task := b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{})
			b.GenerateTitle(task.ID, task.Prompt)
			if got := b.task(task).Title; got != "Fix the login" {
				t.Errorf("the title is %q", got)
			}
			if _, err := b.GenerateAgentSessionTitle(t.Context(), nil, "the login"); err != nil {
				t.Error(err)
			}
			if _, err := b.GenerateCommitMessage(t.Context(), "", prompts.CommitData{Prompt: "the login", DiffStat: "a | 1 +"}); err != nil {
				t.Error(err)
			}
			started := b.launches()
			if len(started) != 3 {
				t.Fatalf("%d agents were started, want 3", len(started))
			}
			for _, l := range started {
				if at := slices.Index(l.Args, "--model"); l.Harness != tc.harness || at < 0 || l.Args[at+1] != tc.model {
					t.Errorf("%s was started with %q, want %s on %s", l.Harness, l.Args, tc.harness, tc.model)
				}
				if !l.Empty {
					t.Errorf("an agent for %q got a folder with files", l.Input)
				}
				if at := slices.Index(l.Args, "--tools"); len(tc.toolless) > 0 && (at < 0 || !slices.Equal(l.Args[at:at+3], tc.toolless)) {
					t.Errorf("an agent that needs no tool was started with %q", l.Args)
				}
			}
		})
	}
}
