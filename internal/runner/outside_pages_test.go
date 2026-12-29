// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/page"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
)

// TestEdge_AnAgentWritesAPage checks that the agent of a task is told once in a conversation
// where a page for the person goes, that a program with a sandbox lets it write there, and that the page is
// in the workspace and not in what the task has changed.
func TestEdge_AnAgentWritesAPage(t *testing.T) {
	t.Parallel()
	for id, end := range map[harness.ID]func(string) reply{harness.Claude: says, harness.Codex: codexSays} {
		t.Run(string(id), func(t *testing.T) {
			t.Parallel()
			b := newBench(t, []string{runner.NewRepo(t)}, nil, withEnv(t, "WALLFACER_SMALL_MODEL=claude"))
			pages := page.Of(b.store.DataDir())
			wrote := end("The plan is there.")
			wrote.Files = map[string]string{filepath.Join(pages.Dir(), "Release plan.html"): "<h1>Plan</h1>"}
			b.follow(taskRules(wrote, end("shorter")))
			task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{
				Prompt: "show me the plan", Sandbox: id, SandboxByActivity: map[store.SandboxActivity]harness.ID{store.SandboxActivityOversight: harness.Claude},
			}))
			if told := b.told(0); strings.Count(told, pages.Tell()) != 1 {
				t.Errorf("the agent is told %q, want once where pages go", told)
			}
			if told := b.told(0); strings.Count(told, "Do not mention them in your answer") != 1 || strings.Index(told, "Do not mention them") < strings.Index(told, pages.Dir()) {
				t.Errorf("the agent is told %q, want after the folders that they are not for the answer", told)
			}
			if files, err := pages.List(); err != nil || len(files) != 1 || files[0].Path != "Release plan.html" {
				t.Errorf("the workspace has the pages %+v, %v", files, err)
			}
			if len(task.CommitHashes) != 0 {
				t.Errorf("the task has the commits %v, want none for a page", task.CommitHashes)
			}

			b.say(task, "shorter")
			b.run(task)
			// Codex begins a new conversation with each turn.
			if told := b.told(1); strings.Contains(told, pages.Tell()) != (id == harness.Codex) {
				t.Errorf("the next turn of %s is told %q, want where pages go only when it does not know", id, told)
			}
			for n := range 2 {
				if told := b.told(n); id == harness.Codex && !strings.Contains(told, "--add-dir "+pages.Dir()) {
					t.Errorf("turn %d of codex is started with %q, want the folder of the pages to be writable", n+1, told)
				}
			}
		})
	}
}
