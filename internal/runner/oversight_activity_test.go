// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/store"
)

// TestEdge_SummaryOfEveryProgram checks what the summary of a task is told about a turn,
// whichever program did it: each use of a tool once, and what the agent said.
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
			`{"type":"item.completed","item":{"id":"1","type":"command_execution","command":"bash -lc 'go test ./...'"}}`,
			`{"type":"item.completed","item":{"id":"2","type":"agent_message","text":"All pass."}}`,
		}, "TEXT: All pass.|TOOL: Bash(go test ./...)"},
		{"a use that only ends", harness.OpenCode, []string{
			`{"type":"tool_use","part":{"callID":"1","tool":"read","state":{"status":"completed","input":{"filePath":"a.go"}}}}`,
			`{"type":"tool_use","part":{"callID":"2","tool":"read","state":{"status":"completed","input":{"filePath":"a.go"}}}}`,
		}, "TOOL: Read(a.go)|TOOL: Read(a.go)"},
		{"several uses in one message", harness.Claude, []string{
			`{"type":"assistant","message":{"content":[{"type":"text","text":"I look."},{"type":"tool_use","id":"1","name":"Grep","input":{"pattern":"TODO","path":"src"}},{"type":"tool_use","id":"2","name":"Notes","input":{"n":1}}]}}`,
			`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"1","content":"src/a.go"}]}}`,
		}, "TEXT: I look.|TOOL: Grep(TODO)|TOOL: Notes"},
		{"a long text", harness.Claude, []string{`{"type":"assistant","message":{"content":[{"type":"text","text":"` + long + `"}]}}`},
			"TEXT: " + truncate(long, 200)},
		{"lines that cannot be read", harness.Claude, []string{
			`{"type":"assistant","message":`, `{"type":"assistant","message":"no object"}`, `{"type":"assistant","message":{"content":[{"type":"tool_use"},{"type":"text","text":"kept"}]}}`,
		}, "TEXT: kept"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, r := setupRunnerWithCmd(t, nil, fakeCmdScript(t, "", 0))
			task, err := s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "p", Sandbox: tc.on})
			if err != nil {
				t.Fatal(err)
			}
			var events bytes.Buffer
			agent := harness.Listen(tc.on, &events)
			_, _ = agent.Write([]byte(strings.Join(tc.lines, "\n")))
			agent.End()
			for turn := range 2 {
				if err := s.SaveTurnOutput(t.Context(), task.ID, turn+1, store.TurnOutput{Events: events.Bytes()}); err != nil {
					t.Fatal(err)
				}
			}
			for from, turns := range map[int]int{1: 2, 2: 1} {
				log, err := r.buildActivityLog(t.Context(), task.ID, from)
				if err != nil || len(log) != turns {
					t.Fatalf("from turn %d: %+v, %v, want %d turns", from, log, err, turns)
				}
				for _, act := range log {
					_, said, _ := strings.Cut(strings.TrimSpace(formatActivityLog([]turnActivity{act})), "]\n  ")
					if got := strings.ReplaceAll(said, "\n  ", "|"); got != tc.want {
						t.Errorf("turn %d: %q, want %q", act.Turn, got, tc.want)
					}
				}
			}
		})
	}
}

// TestEdge_TurnTimestampsSkipUnreadableEvents checks that a span event without
// readable data does not shift the turns after it.
func TestEdge_TurnTimestampsSkipUnreadableEvents(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	got := buildTurnTimestamps([]store.TaskEvent{
		{EventType: store.EventTypeSpanStart, Data: []byte(`"text"`), CreatedAt: at.Add(-time.Hour)},
		{EventType: store.EventTypeSpanStart, Data: []byte(`{"phase":"agent_turn","label":"implementation_1"}`), CreatedAt: at},
	})
	if len(got) != 1 || !got[1].Equal(at) {
		t.Errorf("timestamps = %v, want turn 1 at %v", got, at)
	}
}

// TestEdge_TurnTimestampsOfATaskThatBeganAgain checks that a turn has the time of the last run,
// whose output is the one that is there.
func TestEdge_TurnTimestampsOfATaskThatBeganAgain(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	turn := func(label string, after time.Duration) store.TaskEvent {
		return store.TaskEvent{EventType: store.EventTypeSpanStart, Data: []byte(`{"phase":"agent_turn","label":"` + label + `"}`), CreatedAt: at.Add(after)}
	}
	got := buildTurnTimestamps([]store.TaskEvent{
		turn("agent_turn_1", 0), turn("agent_turn_2", time.Minute),
		turn("agent_turn_1", time.Hour), turn("test_2", 2*time.Hour),
	})
	if !got[1].Equal(at.Add(time.Hour)) || !got[2].Equal(at.Add(2*time.Hour)) || len(got) != 2 {
		t.Errorf("timestamps = %v, want those of the second run", got)
	}
}

// TestEdge_OversightKeepsDistinctTimestamps checks that phases that already
// carry different times keep them.
func TestEdge_OversightKeepsDistinctTimestamps(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)
	phases := []store.OversightPhase{{Timestamp: at}, {Timestamp: at.Add(time.Minute)}}
	got := fillMissingPhaseTimestamps(phases, []turnActivity{{Turn: 1, Timestamp: at.Add(time.Hour)}})
	if !got[0].Timestamp.Equal(at) || !got[1].Timestamp.Equal(at.Add(time.Minute)) {
		t.Errorf("timestamps = %v, %v, want them unchanged", got[0].Timestamp, got[1].Timestamp)
	}
}

// TestEdge_OversightResultMustBeJSON checks each accepted form of the answer
// with broken JSON inside.
func TestEdge_OversightResultMustBeJSON(t *testing.T) {
	t.Parallel()
	for _, in := range []string{`[{"title":]`, `{"phases":[}`, `Here it is: {"phases":[}`} {
		if phases, err := parseOversightResult(in); err == nil || phases != nil {
			t.Errorf("parse %q = %v, %v, want an error", in, phases, err)
		}
	}
}
