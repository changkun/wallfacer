// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"bytes"
	"fmt"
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

// did stores what a program printed as the next turns of a task.
func (b *bench) did(task *store.Task, on harness.ID, turns ...[]string) {
	b.t.Helper()
	for i, lines := range turns {
		var events bytes.Buffer
		agent := harness.Listen(on, &events)
		_, _ = agent.Write([]byte(strings.Join(lines, "\n"))) // into a buffer
		agent.End()
		if err := b.store.SaveTurnOutput(b.t.Context(), task.ID, i+1, store.TurnOutput{Events: events.Bytes()}); err != nil {
			b.t.Fatal(err)
		}
	}
}

// spoke is a line of claude with a text.
func spoke(text string) string {
	return fmt.Sprintf(`{"type":"assistant","message":{"content":[{"type":"text","text":%q}]}}`, text)
}

// summarized has a task summarized, and returns how the agent for that was started.
func (b *bench) summarized(task *store.Task) launch {
	b.t.Helper()
	b.GenerateOversight(task.ID)
	if o, err := b.store.GetOversight(task.ID); err != nil || o.Status != store.OversightStatusReady || len(o.Phases) != 1 {
		b.t.Fatalf("oversight = %+v, %v", o, err)
	}
	all := b.launches()
	return all[len(all)-1]
}

// recordIn returns the record of a turn in the prompt of a summary.
func recordIn(prompt string) string {
	_, record, _ := strings.Cut(prompt, "The record:\n\n")
	return strings.TrimSpace(record)
}

// TestEdge_SummaryOfEveryProgram checks what the summary of a task is told about a turn,
// whichever program did it: each use of a tool once with what it answered, and what the agent
// said.
func TestEdge_SummaryOfEveryProgram(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("é", 300)
	for _, tc := range []struct {
		name  string
		on    harness.ID
		lines []string
		want  string
	}{
		{"a use that starts and ends", harness.Codex, []string{
			`{"type":"item.started","item":{"id":"1","type":"command_execution","command":"bash -lc 'go test ./...'"}}`,
			`{"type":"item.completed","item":{"id":"1","type":"command_execution","command":"bash -lc 'go test ./...'","aggregated_output":"ok a\nok b\n"}}`,
			`{"type":"item.completed","item":{"id":"2","type":"agent_message","text":"All pass."}}`,
		}, "TOOL: Bash(go test ./...)\n  answered ok a\n    ok b\nTEXT: All pass."},
		{"a use that only ends", harness.OpenCode, []string{
			`{"type":"tool_use","part":{"callID":"1","tool":"read","state":{"status":"completed","input":{"filePath":"a.go"}}}}`,
			`{"type":"tool_use","part":{"callID":"2","tool":"read","state":{"status":"completed","input":{"filePath":"a.go"}}}}`,
		}, "TOOL: Read(a.go)\nTOOL: Read(a.go)"},
		{"several uses in one message", harness.Claude, []string{
			`{"type":"assistant","message":{"content":[{"type":"text","text":"I look."},{"type":"tool_use","id":"1","name":"Grep","input":{"pattern":"TODO","path":"src"}},{"type":"tool_use","id":"2","name":"Notes","input":{"n":1}}]}}`,
			`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"2","content":"no such note","is_error":true},{"type":"tool_result","tool_use_id":"1","content":"src/a.go"}]}}`,
		}, "TEXT: I look.\nTOOL: Grep(TODO)\n  with path: src\n  answered src/a.go\nTOOL: Notes\n  with n: 1\n  failed no such note"},
		{"a text that is not cut", harness.Claude, []string{spoke(long)}, "TEXT: " + long},
		{"lines that cannot be read", harness.Claude, []string{
			`{"type":"assistant","message":`, `{"type":"assistant","message":"no object"}`, `{"type":"assistant","message":{"content":[{"type":"tool_use"},{"type":"text","text":"kept"}]}}`,
		}, "TEXT: kept"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			b := newBench(t, nil, always(oversightReply))
			task := b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{})
			b.did(task, tc.on, tc.lines)
			l := b.summarized(task)
			if got := recordIn(l.Input); got != "[Turn 1]\n"+tc.want {
				t.Errorf("the record is %q, want %q", got, tc.want)
			}
			if !l.Empty || !slices.Contains(l.Args, "--strict-mcp-config") {
				t.Errorf("a record that stands in the prompt was read by an agent with tools, in a folder with files: %q", l.Args)
			}
		})
	}
}

// TestEdge_SummaryOfALongTask checks a record that is too long for a prompt: the agent gets it
// whole, as files that it reads and that go afterwards. Its last turn is what a person wants to
// know most.
func TestEdge_SummaryOfALongTask(t *testing.T) {
	t.Parallel()
	b := newBench(t, nil, always(oversightReply, oversightReply))
	task := b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{})
	long := strings.Repeat("I look at one more file. ", 2000)
	b.did(task, harness.Claude, []string{spoke(long)}, []string{spoke("I look again.")}, []string{spoke("The login works now.")})

	l := b.summarized(task)
	prompt := l.Input
	for turn, want := range map[string]string{"turn-001.txt": strings.TrimSpace(long), "turn-002.txt": "I look again.", "turn-003.txt": "The login works now."} {
		if !strings.Contains(l.Material[turn], want) {
			t.Errorf("%s has %d bytes, without what was said", turn, len(l.Material[turn]))
		}
		if !strings.Contains(prompt, turn) {
			t.Errorf("the prompt does not name %s", turn)
		}
	}
	if strings.Contains(prompt, "one more file") || !strings.Contains(prompt, filepath.Base(l.Dir)) {
		t.Errorf("the prompt has %d characters, want the folder %s in the place of the record", len(prompt), l.Dir)
	}
	if got := strings.Join(l.Args, " "); !strings.Contains(got, "--tools Read,Grep,Glob") || strings.Contains(got, "--dangerously") || !strings.Contains(got, "--model haiku") {
		t.Errorf("the agent was started with %q, want one of the small model that reads and does nothing else", got)
	}
	if _, err := os.Stat(l.Dir); !os.IsNotExist(err) {
		t.Errorf("what the agent had to read stays: %v", err)
	}

	b.GenerateTestOversight(task.ID, 1)
	if l := b.launches()[1]; strings.Contains(l.Input, "Turn 1") || !strings.Contains(l.Input, "The login works now.") {
		t.Errorf("the summary of a test that began after turn 1 is told %q", recordIn(l.Input))
	}
}

// TestEdge_SummaryByATemplateOfOnesOwn checks a template that somebody wrote while the whole
// log was a part of the prompt: the agent finds the record all the same.
func TestEdge_SummaryByATemplateOfOnesOwn(t *testing.T) {
	t.Parallel()
	for name, text := range map[string]string{"short": "The login works now.", "long": strings.Repeat("The login works now. ", 500)} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newBench(t, nil, always(oversightReply), func(c *runner.RunnerConfig) {
				own := t.TempDir()
				c.Prompts = prompts.NewManager(own)
				writeFile(t, filepath.Join(own, "oversight.tmpl"), "Our own words. The log:\n{{.ActivityLog}}\nThe end.")
			})
			task := b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{})
			b.did(task, harness.Claude, []string{spoke(text)})
			l := b.summarized(task)
			prompt := strings.Join(l.Args, " ") + l.Input
			if !strings.Contains(prompt, "Our own words.") {
				t.Fatalf("the prompt is not that of the person: %q", prompt)
			}
			if name == "short" && !strings.Contains(prompt, "TEXT: The login works now.") {
				t.Errorf("the prompt lacks the log: %q", prompt)
			}
			if name == "long" && (!strings.Contains(prompt, "turn-001.txt") || !strings.Contains(l.Material["turn-001.txt"], text[:4000])) {
				t.Errorf("the prompt does not lead to the log: %q", prompt)
			}
		})
	}
}

// TestEdge_ARecordHasTimesThatHoldAnywhere checks that the time of a turn, which the agent
// copies into its answer, has its zone. Without it, a summary was off by the distance to UTC.
func TestEdge_ARecordHasTimesThatHoldAnywhere(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{t.TempDir()}, taskRules(says("done")))
	b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{}))
	record := ""
	for _, l := range b.launches() {
		if strings.Contains(l.Input, oversightPrompt) {
			record = recordIn(l.Input)
		}
	}
	_, began, _ := strings.Cut(record, "began ")
	began, _, _ = strings.Cut(began, "]")
	if at, err := time.Parse(time.RFC3339, began); err != nil || time.Since(at).Abs() > time.Hour {
		t.Errorf("the turn began at %q in %q, %v; want now", began, record, err)
	}
}
