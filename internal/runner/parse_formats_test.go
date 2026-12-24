// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/store"
)

// TestEdge_TurnActivityFormats checks which tool calls and texts are read from
// a turn's output: a codex item is counted once however many of its events
// arrive, and a line or block that cannot be read is passed over.
func TestEdge_TurnActivityFormats(t *testing.T) {
	for _, tc := range []struct {
		name         string
		lines        []string
		calls, notes []string
	}{
		{"command started, repeated and completed", []string{
			`{"type":"item.started","item":{"id":"1","type":"command_execution","command":"go test ./..."}}`,
			`{"type":"item.started","item":{"id":"1","type":"command_execution","command":"go test ./..."}}`,
			`{"type":"item.completed","item":{"id":"1","type":"command_execution","command":"go test ./..."}}`,
		}, []string{"Bash(go test ./...)"}, nil},
		{"command completed twice", []string{
			`{"type":"item.completed","item":{"id":"2","type":"command_execution","command":"ls -l"}}`,
			`{"type":"item.completed","item":{"id":"2","type":"command_execution","command":"ls -l"}}`,
		}, []string{"Bash(ls -l)"}, nil},
		{"commands without an id are all counted", []string{
			`{"type":"item.completed","item":{"type":"command_execution","command":"cat a"}}`,
			`{"type":"item.completed","item":{"type":"command_execution","command":"cat a"}}`,
		}, []string{"Read(cat a)", "Read(cat a)"}, nil},
		{"tool started, repeated and completed", []string{
			`{"type":"item.started","item":{"id":"3","type":"read_file","input":{"file_path":"a.go"}}}`,
			`{"type":"item.started","item":{"id":"3","type":"read_file","input":{"file_path":"a.go"}}}`,
			`{"type":"item.completed","item":{"id":"3","type":"read_file","input":{"file_path":"a.go"}}}`,
		}, []string{"Read(a.go)"}, nil},
		{"tool without a name", []string{
			`{"type":"item.completed","item":{"id":"4"}}`,
			`{"type":"assistant","message":{"content":[{"type":"tool_use"},{"type":"text","text":"still here"}]}}`,
		}, nil, []string{"still here"}},
		{"tool named in tool_name", []string{
			`{"type":"assistant","message":{"content":[{"type":"tool_call","tool_name":"bash","input":{"command":"make"}}]}}`,
		}, []string{"Bash(make)"}, nil},
		{"unreadable lines", []string{
			`{"type":"assistant","message":`,
			`{"type":"assistant","message":"no object"}`,
			`{"type":"assistant","message":{"content":[{"type":"text","text":"kept"}]}}`,
		}, nil, []string{"kept"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := parseTurnActivity([]byte(strings.Join(tc.lines, "\n")), 3)
			if got.Turn != 3 || !slices.Equal(got.ToolCalls, tc.calls) || !slices.Equal(got.TextNotes, tc.notes) {
				t.Errorf("activity = %+v, want calls %q and notes %q", got, tc.calls, tc.notes)
			}
		})
	}
}

// TestEdge_TurnTimestampsSkipUnreadableEvents checks that a span event without
// readable data does not shift the turns after it.
func TestEdge_TurnTimestampsSkipUnreadableEvents(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	got := buildTurnTimestamps([]store.TaskEvent{
		{EventType: store.EventTypeSpanStart, Data: []byte(`"text"`), CreatedAt: at.Add(-time.Hour)},
		{EventType: store.EventTypeSpanStart, Data: []byte(`{"phase":"agent_turn","label":"implementation_1"}`), CreatedAt: at},
	})
	if len(got) != 1 || !got[1].Equal(at) {
		t.Errorf("timestamps = %v, want turn 1 at %v", got, at)
	}
}

// TestEdge_OversightKeepsDistinctTimestamps checks that phases that already
// carry different times keep them.
func TestEdge_OversightKeepsDistinctTimestamps(t *testing.T) {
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
	for _, in := range []string{`[{"title":]`, `{"phases":[}`, `Here it is: {"phases":[}`} {
		if phases, err := parseOversightResult(in); err == nil || phases != nil {
			t.Errorf("parse %q = %v, %v, want an error", in, phases, err)
		}
	}
}

// TestEdge_TestVerdictText checks verdicts at the edges of the search: a line of
// symbols below it, a verdict too far above the end, and a count of failures
// beside a count of passes.
func TestEdge_TestVerdictText(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"symbols below the verdict", "Result: PASS\n----- ✓ -----\n", "pass"},
		{"too far above the end", "Result: FAIL\n" + strings.Repeat("log line\n", 15), ""},
		{"failures among passes", "12 passed, 3 failed\nsee the log", "fail"},
	} {
		if got := parseTestVerdict(tc.in, nil, nil); got != tc.want {
			t.Errorf("%s: verdict = %q, want %q", tc.name, got, tc.want)
		}
	}
}
