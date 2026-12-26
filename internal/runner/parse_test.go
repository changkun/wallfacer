// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"flag"
	"os"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/preview/previewtest"
	"latere.ai/x/wallfacer/internal/testenv"
)

func TestMain(m *testing.M) {
	// Re-exec mode: when WALLFACER_FAKE_MODE is set, the test binary acts as a
	// fake agent instead of running tests. This replaces shell scripts that are
	// not portable to Windows.
	if mode := os.Getenv("WALLFACER_FAKE_MODE"); mode != "" {
		runFakeCmd(mode)
		return
	}
	previewtest.Run()
	flag.Parse()
	// Tests must never touch the user's real configuration: a runner built
	// without AgentsDir or FlowsDir creates ~/.wallfacer/agents and
	// ~/.wallfacer/flows. A re-executed fake command inherits the isolated
	// environment, so the branch above needs none of its own.
	os.Exit(testenv.RunIsolated(m))
}

// TestParseHarnessOutput checks what is read from the output of a run.
func TestParseHarnessOutput(t *testing.T) {
	t.Parallel()
	const (
		start  = `{"type":"system","subtype":"init","session_id":"s1","model":"big"}`
		text   = `{"type":"assistant","session_id":"s1","message":{"model":"small","content":[{"type":"text","text":"hi"}]}}`
		result = `{"type":"result","result":"done","session_id":"s1","stop_reason":"end_turn","total_cost_usd":0.5,` +
			`"usage":{"input_tokens":1,"output_tokens":2,"cache_read_input_tokens":3,"cache_creation_input_tokens":4}}`
	)
	done := agentOutput{
		Result: "done", SessionID: "s1", StopReason: "end_turn", Ended: true, TotalCostUSD: 0.5,
		Usage: agentUsage{1, 2, 3, 4}, ActualSandbox: harness.Claude, ObservedModel: "big",
	}
	cutOff := agentOutput{SessionID: "s1", ActualSandbox: harness.Claude, ObservedModel: "big"}
	for _, tc := range []struct {
		name  string
		sb    harness.ID
		lines []string
		want  *agentOutput // nil: an error
	}{
		{"finished", harness.Claude, []string{start, text, result}, &done},
		{"noise around the result", harness.Claude, []string{"a word", start, "{broken", result, `{"type":"debug"}`, `{"type":"assistant","message`}, &done},
		{"another line with the session after the result", harness.Claude, []string{start, result, `{"type":"rate_limit_event","session_id":"s1"}`}, &done},
		{"cut off", harness.Claude, []string{start, text}, &cutOff},
		{"the last result counts", harness.Claude, []string{`{"result":"first","session_id":"s0","stop_reason":"max_tokens","total_cost_usd":9}`, start, result}, &done},
		{"without a type and a reason to stop", harness.Claude, []string{`{"result":"which?","session_id":"s1"}`},
			&agentOutput{Result: "which?", SessionID: "s1", Ended: true, ActualSandbox: harness.Claude}},
		{"error with its messages apart", harness.Claude, []string{`{"type":"result","subtype":"error_during_execution","is_error":true,"session_id":"s1","errors":["one","two"]}`},
			&agentOutput{Result: "one\ntwo", SessionID: "s1", IsError: true, Ended: true, ActualSandbox: harness.Claude}},
		{"session from an earlier line", harness.Codex, []string{`{"type":"thread.started","thread_id":"t1"}`, `{"type":"turn.completed","result":"done"}`},
			&agentOutput{Result: "done", SessionID: "t1", StopReason: "end_turn", Ended: true, ActualSandbox: harness.Codex}},
		{"the last text is the answer, a thought is not", harness.OpenCode, []string{
			`{"type":"text","sessionID":"s","part":{"type":"text","text":"the answer"}}`,
			`{"type":"reasoning","sessionID":"s","part":{"type":"reasoning","text":"a thought"}}`,
			`{"type":"result","sessionID":"s","result":"","is_error":false,"stop_reason":"end_turn"}`,
		}, &agentOutput{Result: "the answer", SessionID: "s", StopReason: "end_turn", Ended: true, ActualSandbox: harness.OpenCode}},
		{"nothing", harness.Claude, nil, nil},
		{"no event", harness.Claude, []string{"plain words", "{}", "{broken"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseHarnessOutput(tc.sb, strings.Join(tc.lines, "\n"))
			if tc.want == nil {
				if err == nil || got != nil {
					t.Errorf("got %+v, %v, want an error", got, err)
				}
				return
			}
			if err != nil || *got != *tc.want {
				t.Errorf("got  %+v, %v\nwant %+v", got, err, *tc.want)
			}
		})
	}
}

// FuzzParseHarnessOutput checks that no output breaks the parser.
func FuzzParseHarnessOutput(f *testing.F) {
	for _, seed := range []string{"", "{", "{}\n{}", "\x00{\"session_id\":\"x\"}", `{"type":"result","usage":{}}`, `{"type":"assistant","message":"text"}`, `{"type":"item.completed","item":[]}`} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		for _, sb := range []harness.ID{harness.Claude, harness.Codex, harness.Cursor, harness.OpenCode, harness.Pi} {
			if out, err := parseHarnessOutput(sb, raw); (out == nil) == (err == nil) {
				t.Errorf("%s: output %+v with error %v", sb, out, err)
			}
		}
	})
}
