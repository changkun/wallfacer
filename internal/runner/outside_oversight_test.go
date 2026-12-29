// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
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
		}, "1 TOOL: Bash(go test ./...)\n  answered ok a\n    ok b\n2 TEXT: All pass."},
		{"a use that only ends", harness.OpenCode, []string{
			`{"type":"tool_use","part":{"callID":"1","tool":"read","state":{"status":"completed","input":{"filePath":"a.go"}}}}`,
			`{"type":"tool_use","part":{"callID":"2","tool":"read","state":{"status":"completed","input":{"filePath":"a.go"}}}}`,
		}, "1 TOOL: Read(a.go)\n2 TOOL: Read(a.go)"},
		{"several uses in one message", harness.Claude, []string{
			`{"type":"assistant","message":{"content":[{"type":"text","text":"I look."},{"type":"tool_use","id":"1","name":"Grep","input":{"pattern":"TODO","path":"src"}},{"type":"tool_use","id":"2","name":"Notes","input":{"n":1}}]}}`,
			`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"2","content":"no such note","is_error":true},{"type":"tool_result","tool_use_id":"1","content":"src/a.go"}]}}`,
		}, "1 TEXT: I look.\n2 TOOL: Grep(TODO)\n  with path: src\n  answered src/a.go\n3 TOOL: Notes\n  with n: 1\n  failed no such note"},
		{"a text that is not cut", harness.Claude, []string{spoke(long)}, "1 TEXT: " + long},
		{"lines that cannot be read", harness.Claude, []string{
			`{"type":"assistant","message":`, `{"type":"assistant","message":"no object"}`, `{"type":"assistant","message":{"content":[{"type":"tool_use"},{"type":"text","text":"kept"}]}}`,
		}, "1 TEXT: kept"},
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

// TestEdge_ASummaryKnowsWhatWasRun checks that a phase has the time, the tools and all the
// commands of what it covers. They are taken from the record: an agent that copies them needs
// ten times as long for a summary, and leaves some out.
func TestEdge_ASummaryKnowsWhatWasRun(t *testing.T) {
	t.Parallel()
	ran := func(command string) string {
		return fmt.Sprintf(`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","input":{"command":%q}}]}}`, command)
	}
	read := `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Read","input":{"file_path":"a.go"}}]}}`
	turns := [][]string{{ran("ls"), read, ran("go test ./...")}, {ran("go test ./..."), spoke("Done.")}}
	for name, tc := range map[string]struct {
		answer string
		want   []store.OversightPhase
	}{
		"where each begins": {
			`{"phases":[{"begins":1,"title":"Looked"},{"begins":3,"title":"Tested","actions":["a.go"]}]}`,
			[]store.OversightPhase{
				{Turn: 1, Title: "Looked", ToolsUsed: []string{"Bash", "Read"}, Commands: []string{"ls"}},
				{Turn: 1, Title: "Tested", ToolsUsed: []string{"Bash"}, Commands: []string{"go test ./...", "go test ./..."}, Actions: []string{"a.go"}},
			},
		},
		"the start is not said": {
			`{"phases":[{"begins":2,"title":"All"}]}`,
			[]store.OversightPhase{{Turn: 1, Title: "All", ToolsUsed: []string{"Bash", "Read"}, Commands: []string{"ls", "go test ./...", "go test ./..."}}},
		},
		"a number that there is not": {
			`{"phases":[{"begins":1,"title":"All"},{"begins":99,"title":"More"}]}`,
			[]store.OversightPhase{{Turn: 1, Title: "All", ToolsUsed: []string{"Bash", "Read"}, Commands: []string{"ls", "go test ./...", "go test ./..."}}, {Title: "More"}},
		},
		"in the words of an earlier prompt": {
			`{"phases":[{"title":"All","tools_used":["Read"],"commands":["ls"]}]}`,
			[]store.OversightPhase{{Title: "All", ToolsUsed: []string{"Read"}, Commands: []string{"ls"}}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newBench(t, nil, always(says(tc.answer)))
			task := b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{})
			b.did(task, harness.Claude, turns...)
			b.GenerateOversight(task.ID)
			got, err := b.store.GetOversight(task.ID)
			for i := range got.Phases {
				got.Phases[i].Timestamp = time.Time{} // see TestEdge_APhaseHasTheTimeAtWhichItBegan
			}
			if err != nil || !reflect.DeepEqual(got.Phases, tc.want) {
				t.Errorf("phases = %+v, %v; want %+v", got.Phases, err, tc.want)
			}
		})
	}
}

// TestEdge_APhaseHasTheTimeAtWhichItBegan checks that the phases of one turn have times of their
// own, by which the console puts each step under its phase.
func TestEdge_APhaseHasTheTimeAtWhichItBegan(t *testing.T) {
	t.Parallel()
	b := newBench(t, nil, always(says(`{"phases":[{"begins":1,"title":"Looked"},{"begins":3,"title":"Tested"},{"begins":4,"title":"Went on"}]}`)))
	task := b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{})
	for turn, events := range map[int]string{
		1: `{"kind":"assistant","text":"I look.","at":1000}
{"kind":"tool_start","tool":{"id":"a","name":"Read"},"at":2000}
{"kind":"tool_end","tool":{"id":"a"},"at":2500}
{"kind":"tool_start","tool":{"id":"b","name":"Bash"},"at":3000}
`,
		2: `{"kind":"assistant","text":"I go on.","at":9000}` + "\n",
	} {
		if err := b.store.SaveTurnOutput(t.Context(), task.ID, turn, store.TurnOutput{Events: []byte(events)}); err != nil {
			t.Fatal(err)
		}
	}
	b.GenerateOversight(task.ID)
	o, err := b.store.GetOversight(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range o.Phases {
		got = append(got, fmt.Sprintf("%s in turn %d at %d", p.Title, p.Turn, p.Timestamp.UnixMilli()))
	}
	if want := []string{"Looked in turn 1 at 1000", "Tested in turn 1 at 3000", "Went on in turn 2 at 9000"}; !slices.Equal(got, want) {
		t.Errorf("phases = %q, want %q", got, want)
	}
}

// TestEdge_ASummaryHasTheTimeOfItsTurns checks the time of a phase, and that the record tells
// it with its zone: an agent that was asked to copy it gave a time that was off by the distance
// to UTC.
func TestEdge_ASummaryHasTheTimeOfItsTurns(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{t.TempDir()}, []rule{
		{Match: oversightPrompt, Replies: []reply{says(`{"phases":[{"begins":1,"title":"Did it"}]}`)}},
		{Match: "", Replies: []reply{{Stdout: spoke("I do it.") + "\n" + says("done").Stdout}}},
	})
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{}))
	now := func(at time.Time) bool { return time.Since(at).Abs() < time.Hour }
	if o, err := b.store.GetOversight(task.ID); err != nil || len(o.Phases) != 1 || !now(o.Phases[0].Timestamp) {
		t.Errorf("oversight = %+v, %v; want a phase of now", o, err)
	}
	record := recordIn(b.launches()[1].Input)
	_, began, _ := strings.Cut(record, "began ")
	began, _, _ = strings.Cut(began, "]")
	if at, err := time.Parse(time.RFC3339, began); err != nil || !now(at) {
		t.Errorf("the turn began at %q in %q, %v; want now", began, record, err)
	}
}
