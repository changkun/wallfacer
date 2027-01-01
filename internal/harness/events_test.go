// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"bytes"
	"encoding/json/v2"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// tell returns the events that a listener writes about an output, one short line each. What the
// run has used so far is no line: it has to add up to what the listener knows of it.
func tell(t *testing.T, program ID, output string) (Output, []string) {
	t.Helper()
	var written bytes.Buffer
	l := Listen(program, &written)
	for piece := range slices.Chunk([]byte(output), 7) { // lines arrive in pieces
		if n, err := l.Write(piece); n != len(piece) || err != nil {
			t.Fatalf("a listener took %d of %d bytes: %v", n, len(piece), err)
		}
	}
	l.End()
	var told []string
	var used Usage
	for e := range ReadEvents(written.Bytes()) {
		if e.Kind == KindUsed {
			used = *e.Usage
			continue
		}
		line := string(e.Kind)
		if e.Tool != nil {
			line += " " + e.Tool.Name
			if e.Kind == KindToolCallStart || e.Tool.Error == "" {
				line += " " + string(e.Tool.Input)
			}
			if e.Tool.Error != "" {
				line += "failed: " + strings.TrimSpace(e.Tool.Error)
			}
		}
		if e.Text != "" {
			line += ": " + e.Text
		}
		if e.Helper != "" {
			line = "helper " + line
		}
		told = append(told, strings.TrimSpace(line))
	}
	if used != l.SoFar {
		t.Errorf("the last event about the use has %+v, want %+v", used, l.SoFar)
	}
	return l.Output, told
}

// TestPrograms checks that every program tells its runs in the same words, with a recording
// of each. An adapter for another program needs one here.
func TestPrograms(t *testing.T) {
	t.Parallel()
	const files = "Files in `/private/tmp/cursor-fixture`"
	recordings := map[ID][]struct {
		file string
		told []string // up to a cut in long lines
		want Output   // without what is in told
	}{
		Claude: {{"headless-run.ndjson", []string{
			"system_init",
			"thinking: I should list the directory first.",
			"assistant: Let me look.",
			`tool_start Bash {"command":"ls","description":"List the files"}`,
			"tool_end",
			`tool_start Read {"file_path":"/private/tmp/fixture/nope"}`,
			"tool_end failed: File does not exist.",
			"assistant: There is one file.",
			"result: There is one file.",
		}, Output{
			SessionID: "5b0c7a52-9d0e-4c1b-8f0a-7f6f3a1f2c11", StopReason: "end_turn", Model: "claude-opus-4-6[1m]",
			Usage: Usage{InputTokens: 100, OutputTokens: 50, CacheReadTokens: 5, CacheCreationTokens: 10, CostUSD: 0.05},
			SoFar: Usage{InputTokens: 100, OutputTokens: 50, CacheReadTokens: 5, CacheCreationTokens: 10}, // the cost comes at the end
		}}, {"helpers.ndjson", []string{ // one that works in the background, and whose end wakes the agent
			"system_init",
			`tool_start Agent {"description":"Write parse.py"`,
			"helper assistant: I'll help you with a date parser.",
			"assistant: I wait for the parser.",
			`helper tool_start Write {"file_path":"dates/parse.py"}`,
			"helper tool_end",
			"tool_end",
			"assistant: The parser is written.",
			"result: I wait for the parser.",
			"result: The parser is written.",
		}, Output{
			SessionID: "7f0c1f6e-6f0f-4f0e-9d3a-0a4c1d2b3e4f", StopReason: "end_turn", Model: "claude-haiku-4-5",
			Usage: Usage{InputTokens: 40, OutputTokens: 20, CostUSD: 0.04},
			SoFar: Usage{InputTokens: 40, OutputTokens: 20},
		}}},
		Codex: {{"headless-run.ndjson", []string{
			"system_init",
			"thinking: I should list the directory, then read the missing file to confirm.",
			`tool_end Bash {"command":"ls -la /private/tmp/codex-fixture"}`,
			"tool_end Bashfailed: cat: nope: No such file or directory",
			"assistant: There is one file: `a.txt` (6 bytes). The second file does not exist.",
			"result",
			"result: There is one file: `a.txt` (6 bytes). The second file does not exist.",
		}, Output{
			SessionID: "0199a1b2-c3d4-7e8f-9012-3456789abcde", StopReason: "end_turn",
			Usage: Usage{InputTokens: 940, OutputTokens: 72, CacheReadTokens: 300},
		}}},
		// The first is written after the documentation of Grok Build, the second is a run of the
		// CLI of Cursor that a task of an earlier version can have.
		Grok: {{"headless-run.ndjson", []string{
			"system_init",
			"thinking: I should list the directory first.",
			"assistant: Let me look.",
			`tool_start Bash {"command":"ls","description":"List the files"}`,
			`tool_start Read {"file_path":"nope"}`,
			"tool_end",
			"tool_end failed: File not found: nope",
			"assistant: There is one file.",
			"result: There is one file.",
		}, Output{
			SessionID: "0197c1f2-6b0e-7c11-9a57-2f1d0c9b8e44", StopReason: "end_turn", Model: "grok-4.7",
			Usage: Usage{InputTokens: 812, OutputTokens: 85, CacheReadTokens: 700, CostUSD: 0.0021},
			SoFar: Usage{InputTokens: 812, OutputTokens: 85, CacheReadTokens: 700}, // the cost comes at the end
		}}, {"cursor-agent.ndjson", []string{
			"system_init",
			`tool_start Bash {"command":"ls -la /private/tmp/cursor-fixture"`,
			`tool_end Bash {"command":"ls -la /private/tmp/cursor-fixture"`,
			"assistant: " + files,
			"result: " + files,
		}, Output{
			SessionID: "4376b17a-1161-4246-a252-5025fb693464", Model: "Composer 2.5 Fast",
			Usage: Usage{InputTokens: 5152, OutputTokens: 185, CacheReadTokens: 19776},
		}}},
		OpenCode: {{"success.jsonl", []string{
			"system_init", "assistant: Hello! Done.", "result: Hello! Done.",
		}, Output{
			SessionID: "ses_abc123", StopReason: "end_turn",
			Usage: Usage{InputTokens: 1200, OutputTokens: 85, CacheReadTokens: 900, CacheCreationTokens: 300, CostUSD: 0.0042},
			SoFar: Usage{InputTokens: 1200, OutputTokens: 85, CacheReadTokens: 900, CacheCreationTokens: 300, CostUSD: 0.0042},
		}}, {"tool-calls.jsonl", []string{
			"system_init",
			`tool_end Bash {"command":"ls"}`,
			"tool_end Bashfailed: cat: nope: No such file or directory",
			"assistant: Listed the directory; the second file was missing.",
			"thinking: thinking about the directory listing",
			"result: Listed the directory; the second file was missing.",
		}, Output{
			SessionID: "ses_tools", StopReason: "end_turn",
			Usage: Usage{InputTokens: 540, OutputTokens: 40, CostUSD: 0.0011},
			SoFar: Usage{InputTokens: 540, OutputTokens: 40, CostUSD: 0.0011},
		}}},
		Pi: {{"headless-run.ndjson", []string{
			"system_init",
			"assistant: Let me list the files.",
			`tool_start Bash {"command":"ls -la /private/tmp/pi-fixture"}`,
			"tool_end Bash",
			"assistant: There is one file: a.txt (6 bytes).",
			"result: There is one file: a.txt (6 bytes).",
		}, Output{
			SessionID: "7f1c0e2a-3b4d-4a5e-9c6f-1a2b3c4d5e6f", StopReason: "stop", Model: "claude-sonnet-4-5",
			Usage: Usage{InputTokens: 2520, OutputTokens: 98, CacheReadTokens: 1200, CacheCreationTokens: 12},
			SoFar: Usage{InputTokens: 2520, OutputTokens: 98, CacheReadTokens: 1200, CacheCreationTokens: 12},
		}}},
		Topos: {{"run.ndjson", []string{
			"system_init",
			"assistant: Let me look.",
			`tool_start Bash {"command":"ls"}`,
			"tool_end Bash",
			`tool_start Read {"path":"nope"}`,
			"tool_end Readfailed: open nope: no such file or directory",
			"assistant: There is one file.",
			"result: There is one file.",
		}, Output{
			StopReason: "end_turn", Model: "claude-sonnet-4-6",
			Usage: Usage{InputTokens: 30, OutputTokens: 8, CacheReadTokens: 7, CacheCreationTokens: 2, CostUSD: 0.0015},
			SoFar: Usage{InputTokens: 30, OutputTokens: 8},
		}}, {"agent.ndjson", []string{
			"system_init",
			"thinking: I should list the directory first.",
			`tool_start Bash {"command":"ls"}`,
			"tool_end",
			`tool_start Bash {"command":"cat nope"}`,
			"tool_end failed: cat: nope: No such file or directory",
			"assistant: There is one file.",
			"result: There is one file.",
		}, Output{
			SessionID: "ses_01MB3N67S2WGVH0JBMR6W6CKBW", StopReason: "end_turn", Model: "claude-opus-5-6",
			Usage: Usage{InputTokens: 30, OutputTokens: 15, CacheReadTokens: 300},
			SoFar: Usage{InputTokens: 30, OutputTokens: 15, CacheReadTokens: 300},
		}}},
	}
	for _, id := range All() {
		if len(recordings[id]) == 0 {
			t.Errorf("%s has no recording", id)
		}
		for _, r := range recordings[id] {
			t.Run(fmt.Sprintf("%s/%s", id, r.file), func(t *testing.T) {
				output, err := os.ReadFile(filepath.Join("testdata", string(id), r.file))
				if err != nil {
					t.Fatal(err)
				}
				got, told := tell(t, id, string(output))
				if !slices.EqualFunc(told, r.told, strings.HasPrefix) {
					t.Errorf("told\n%s\nwant\n%s", strings.Join(told, "\n"), strings.Join(r.told, "\n"))
				}
				if !got.Ended || got.Failed || got.Answer != got.Said[len(got.Said)-1] {
					t.Errorf("ended %v, failed %v, answer %q", got.Ended, got.Failed, got.Answer)
				}
				if got.SessionID != r.want.SessionID || got.StopReason != r.want.StopReason || got.Model != r.want.Model || got.Usage != r.want.Usage || got.SoFar != r.want.SoFar {
					t.Errorf("got  %+v\nwant %+v", got, r.want)
				}
			})
		}
	}
}

// TestOutput checks what is known of a run after unusual output.
func TestOutput(t *testing.T) {
	t.Parallel()
	const (
		start  = `{"type":"system","subtype":"init","session_id":"s1","model":"big"}`
		text   = `{"type":"assistant","session_id":"s1","message":{"model":"small","content":[{"type":"text","text":"hi"}]}}`
		result = `{"type":"result","result":"done","session_id":"s1","stop_reason":"end_turn","total_cost_usd":0.5}`
	)
	done := Output{Answer: "done", SessionID: "s1", StopReason: "end_turn", Model: "big", Usage: Usage{CostUSD: 0.5}, Ended: true, Read: true}
	for _, tc := range []struct {
		name    string
		program ID
		lines   []string
		want    Output
	}{
		{"noise around the result", Claude, []string{"a word", start, "{broken", result, `{"type":"debug"}`, `{"type":"assistant","message`}, done},
		{"another line with the session after the result", Claude, []string{start, result, `{"type":"rate_limit_event","session_id":"s1"}`}, done},
		{"the last result counts", Claude, []string{`{"result":"first","session_id":"s0","stop_reason":"max_tokens","total_cost_usd":9}`, start, result},
			done},
		{"without a type and a reason to stop", Claude, []string{`{"result":"which?","session_id":"s1"}`},
			Output{Answer: "which?", SessionID: "s1", Ended: true, Read: true}},
		{"a cost without tokens", Claude, []string{`{"type":"result","total_cost_usd":2}`}, Output{Usage: Usage{CostUSD: 2}, Ended: true, Read: true}},
		{"a run that goes on with a session, whose cost is in the total too", Claude,
			[]string{`{"type":"result","total_cost_usd":0.75,"usage":{"input_tokens":4,"output_tokens":3},"model_usage_since_last_result":{"big":{"inputTokens":4,"outputTokens":3,"thinkingTokens":1,"cacheReadInputTokens":50,"cacheCreationInputTokens":6,"costUSD":0.25},"small":{"inputTokens":2,"costUSD":0.125}}}`},
			Output{Usage: Usage{InputTokens: 6, OutputTokens: 3, ThinkingTokens: 1, CacheReadTokens: 50, CacheCreationTokens: 6, CostUSD: 0.375}, Ended: true, Read: true}},
		{"a run that ends once more after its helpers", Claude,
			[]string{`{"type":"result","total_cost_usd":2,"model_usage_since_last_result":{"big":{"outputTokens":3,"costUSD":0.5}}}`, `{"type":"result","total_cost_usd":3,"model_usage_since_last_result":{"big":{"outputTokens":4,"costUSD":1}}}`},
			Output{Usage: Usage{OutputTokens: 7, CostUSD: 1.5}, Ended: true, Read: true}},
		{"a message that no model wrote", Claude, []string{`{"type":"assistant","session_id":"s1","message":{"model":"<synthetic>","content":[]}}`, `{"type":"result","is_error":true,"result":"Not logged in"}`},
			Output{Answer: "Not logged in", SessionID: "s1", Ended: true, Failed: true, Read: true}},
		{"an error with its messages apart", Claude, []string{`{"type":"result","is_error":true,"session_id":"s1","errors":["one","two"]}`},
			Output{Answer: "one\ntwo", SessionID: "s1", Ended: true, Failed: true, Read: true}},
		{"a session from an earlier line", Codex, []string{`{"type":"thread.started","thread_id":"t1"}`, `{"type":"turn.completed","result":"done"}`},
			Output{Answer: "done", SessionID: "t1", StopReason: "end_turn", Ended: true, Read: true}},
		{"a turn that failed", Codex, []string{`{"type":"turn.failed","error":{"message":"no such model"}}`},
			Output{Answer: "no such model", Ended: true, Failed: true, Read: true}},
		{"a turn that the provider refused", Codex, []string{`{"type":"turn.failed","error":{"message":"{\"type\":\"error\",\"status\":400,\"error\":{\"type\":\"invalid_request_error\",\"message\":\"This model is not supported.\"}}"}}`},
			Output{Answer: "This model is not supported.", Ended: true, Failed: true, Read: true}},
		{"a fault that the program got over", Codex, []string{`{"type":"error","message":"Reconnecting"}`, `{"type":"turn.completed","result":"done"}`},
			Output{Answer: "done", StopReason: "end_turn", Ended: true, Read: true}},
		{"tokens from the cache by either name", Codex, []string{`{"type":"turn.completed","usage":{"input_tokens":9,"cached_input_tokens":4}}`},
			Output{StopReason: "end_turn", Usage: Usage{InputTokens: 5, CacheReadTokens: 4}, Ended: true, Read: true}},
		{"an error of the provider", OpenCode, []string{`{"type":"error","sessionID":"s","error":{"name":"ProviderAuthError","data":{"message":"sign in"}}}`},
			Output{Answer: "sign in", SessionID: "s", Ended: true, Failed: true, Read: true}},
		{"an error without a message", OpenCode, []string{`{"type":"error","error":{"name":"X","data":{"providerID":"anthropic"}}}`},
			Output{Answer: `{"providerID":"anthropic"}`, Ended: true, Failed: true, Read: true}},
		{"a session that is not there", Grok, []string{`{"type":"result","subtype":"error_during_execution","is_error":true,"errors":["Session does not exist"],"total_cost_usd":0,"usage":{"input_tokens":0,"output_tokens":0},"session_id":"s"}`},
			Output{Answer: "Session does not exist", SessionID: "s", Ended: true, Failed: true, Read: true}},
		{"an earlier result that failed", Grok, []string{`{"type":"result","is_error":true,"result":"no","usage":{"inputTokens":3},"session_id":"s"}`},
			Output{Answer: "no", SessionID: "s", Usage: Usage{InputTokens: 3}, Ended: true, Failed: true, Read: true}},
		{"a request that failed", Pi, []string{`{"type":"agent_end","messages":[{"role":"assistant","content":[],"stopReason":"error","errorMessage":"overloaded"}]}`},
			Output{Answer: "overloaded", StopReason: "error", Ended: true, Failed: true, Read: true}},
		{"a request that is tried again", Pi, []string{`{"type":"agent_end","willRetry":true,"messages":[{"role":"assistant","content":[],"stopReason":"error"}]}`}, Output{}},
		{"an end without a message", Pi, []string{`{"type":"agent_end","messages":[{"role":"user","content":"hi"}]}`}, Output{Ended: true, Read: true}},
		{"nothing", Claude, nil, Output{}},
		{"no event", Claude, []string{"plain words", "{}", "{broken"}, Output{}},
		{"kinds of lines that are not known", Claude, []string{`{"type":"future","session_id":"s"}`}, Output{SessionID: "s"}},
		{"kinds of lines that are not known", Codex, []string{`{"type":"thread.future"}`, `{"type":"item.completed","item":{"type":"todo_list"}}`}, Output{}},
		{"kinds of lines that are not known", Grok, []string{`{"type":"future_event"}`}, Output{}},
		{"kinds of lines that are not known", OpenCode, []string{`{"type":"file_edited","sessionID":"s"}`}, Output{SessionID: "s"}},
		{"kinds of lines that are not known", Pi, []string{`{"type":"queue_update","steering":[]}`}, Output{}},
		{"a program that this version does not know", "future", []string{start, result}, done},
	} {
		t.Run(string(tc.program)+"/"+tc.name, func(t *testing.T) {
			got := Read(tc.program, strings.Join(tc.lines, "\n"))
			if fmt.Sprintf("%+v", got) != fmt.Sprintf("%+v", tc.want) {
				t.Errorf("got  %+v\nwant %+v", got, tc.want)
			}
		})
	}
	if got := Read(Claude, start+"\n"+text); got.Ended || got.Answer != "" || got.Words() != "hi" || got.SessionID != "s1" || got.Model != "big" {
		t.Errorf("a run that was cut off: %+v", got)
	}
	answer := Read(OpenCode, `{"type":"text","part":{"text":"the answer"}}`+"\n"+`{"type":"reasoning","part":{"text":"a thought"}}`+"\n"+`{"type":"result"}`)
	if answer.Answer != "the answer" {
		t.Errorf("a result without words: %+v, want the last ones of the agent", answer)
	}
}

// TestWords checks what is the answer of a run whose program tells each text of the agent apart,
// and as the result only the last one.
func TestWords(t *testing.T) {
	t.Parallel()
	text := func(words string) string { return `{"type":"text","part":{"text":"` + words + `"}}` }
	const step = `{"type":"reasoning","part":{"text":"a thought"}}`
	for name, tc := range map[string]struct {
		lines []string
		want  string
	}{
		"two texts at the end":  {[]string{text("I look."), step, text("Two things."), text("Yes?"), `{"type":"result"}`}, "Two things.\n\nYes?"},
		"another result":        {[]string{text("I write it down."), `{"type":"result","result":"Done."}`}, "Done."},
		"a step at the end":     {[]string{text("I look."), text("It is there."), step, `{"type":"result"}`}, "It is there."},
		"cut off in a step":     {[]string{text("I look."), step, text("I look again."), step}, "I look.\n\nI look again."},
		"cut off in the answer": {[]string{text("I look."), step, text("Two things.")}, "Two things."},
	} {
		run := Read(OpenCode, strings.Join(tc.lines, "\n"))
		if got := run.Words(); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}

// TestEventsOfTools checks that the tools of the programs have one name and one form.
func TestEventsOfTools(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		program ID
		line    string
		want    []string
	}{
		{Codex, `{"type":"item.started","item":{"id":"1","type":"command_execution","command":"/bin/bash -lc 'go test ./...'"}}`, []string{`tool_start Bash {"command":"go test ./..."}`}},
		{Codex, `{"type":"item.started","item":{"id":"1","type":"agent_message","text":""}}`, nil},
		{Codex, `{"type":"item.completed","item":{"id":"1","type":"command_execution","command":"x","status":"failed"}}`, []string{"tool_end Bashfailed: failed"}},
		{Codex, `{"type":"item.completed","item":{"id":"1","type":"file_change","changes":[{"path":"a.go","kind":"add"},{"path":"b.go","kind":"update"}],"status":"completed"}}`,
			[]string{`tool_end Edit {"file_path":"a.go"}`, `tool_end Edit {"file_path":"b.go"}`}},
		{Codex, `{"type":"item.completed","item":{"id":"1","type":"mcp_tool_call","server":"s","tool":"look","arguments":{"q":1},"status":"completed"}}`, []string{`tool_end look {"q":1}`}},
		{Codex, `{"type":"item.completed","item":{"id":"1","type":"web_search","query":"go 1.27"}}`, []string{`tool_end WebSearch {"query":"go 1.27"}`}},
		{Codex, `{"type":"item.completed","item":{"id":"1","type":"error","message":"careful"}}`, []string{"error: careful"}},
		{Grok, `{"type":"tool_call","subtype":"started","tool_call":{"toolCallId":"t","readToolCall":{"args":{"path":"a.go"}},"description":"d"}}`, []string{`tool_start Read {"path":"a.go"}`}},
		{Grok, `{"type":"tool_call","subtype":"completed","tool_call":{"readToolCall":{"args":{"path":"a.go"},"result":{"error":{"message":"gone"}}}}}`, []string{"tool_end Readfailed: gone"}},
		{Grok, `{"type":"tool_call","subtype":"completed","tool_call":{"toolCallId":"t","readFile":{}}}`, []string{`tool_end Read {"toolCallId":"t","readFile":{}}`}},
		{Grok, `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"1","name":"list_dir","input":{"target_directory":"src"}},{"type":"tool_use","id":"2","name":"search_replace","input":{"file_path":"a.go","old_string":"a"}}]}}`,
			[]string{`tool_start LS {"path":"src"}`, `tool_start Edit {"file_path":"a.go","old_string":"a"}`}},
		{OpenCode, `{"type":"tool_use","part":{"callID":"1","tool":"edit","state":{"status":"running","input":{"filePath":"a.go"}}}}`, []string{`tool_start Edit {"filePath":"a.go"}`}},
		{Pi, `{"type":"tool_execution_end","toolCallId":"1","toolName":"bash","result":"boom","isError":true}`, []string{"tool_end Bashfailed: boom"}},
		{Pi, `{"type":"message_end","message":{"role":"assistant","content":[{"type":"thinking","thinking":"hm"},{"type":"text","text":"ok"}]}}`, []string{"thinking: hm", "assistant: ok"}},
		{Pi, `{"type":"message_end","message":{"role":"assistant","content":"only a text"}}`, nil},
		{Pi, `{"type":"message_end","message":{"role":"user","content":[{"type":"text","text":"ok"}]}}`, nil},
		{Claude, `{"type":"user","message":{"content":"a person"}}`, nil},
		{Claude, `{"type":"assistant","message":{"content":{"type":"text","text":"alone"}}}`, []string{"assistant: alone"}},
	} {
		_, told := tell(t, tc.program, tc.line)
		if len(tc.want) > 0 {
			tc.want = append([]string{"system_init"}, tc.want...)
		}
		if !slices.Equal(told, tc.want) {
			t.Errorf("%s: %s\ntold %q\nwant %q", tc.program, tc.line, told, tc.want)
		}
	}
}

// TestEventsOfHelpers checks what is told about work that goes on beside the agent: what the
// helper has come to, and in the end what the whole run has used.
func TestEventsOfHelpers(t *testing.T) {
	t.Parallel()
	recorded, err := os.ReadFile(filepath.Join("testdata", string(Claude), "helpers.ndjson"))
	if err != nil {
		t.Fatal(err)
	}
	var written bytes.Buffer
	_, _ = Listen(Claude, &written).Write(recorded)
	var ended, last Event
	for e := range ReadEvents(written.Bytes()) {
		if e.Kind == KindToolCallEnd && e.Helper == "" {
			ended = e
		}
		last = e
	}
	if ended.Tool == nil || ended.Tool.ID != "toolu_1" || ended.Tool.Output != "The parser reads ISO dates." {
		t.Errorf("the helper ended with %+v", ended.Tool)
	}
	if want := (Usage{InputTokens: 40, OutputTokens: 20, CostUSD: 0.04}); last.Kind != KindResult || last.Usage == nil || *last.Usage != want {
		t.Errorf("the run ended with %+v, want the use %+v", last, want)
	}
	if words := Read(Claude, `{"type":"assistant","message":{"content":[{"type":"text","text":"mine"}]}}`+"\n"+
		`{"type":"assistant","parent_tool_use_id":"toolu_1","message":{"content":[{"type":"text","text":"not mine"}]}}`); words.Words() != "mine" {
		t.Errorf("the agent said %q", words.Words())
	}
	_, told := tell(t, Claude, `{"type":"system","subtype":"task_notification","tool_use_id":"t","status":"failed","summary":"no such model"}`)
	if want := []string{"system_init", "tool_end failed: no such model"}; !slices.Equal(told, want) {
		t.Errorf("a helper that failed: %q, want %q", told, want)
	}
}

// TestReason checks why a run failed, in the words of each program.
func TestReason(t *testing.T) {
	t.Parallel()
	const works = `{"type":"assistant","message":{"content":[{"type":"text","text":"hi"}]}}` + "\n"
	failed := func(words string) string { return `{"type":"result","is_error":true,"result":"` + words + `"}` }
	for _, tc := range []struct {
		output, beside string
		want           Reason
	}{
		{`{"type":"result","is_error":true,"errors":["No conversation found with session ID: x"]}`, "", ReasonSessionLost},
		{failed("exit code 1"), "Error: thread/resume failed: no rollout found for thread id x", ReasonSessionLost},
		{"", "Session not found: x", ReasonSessionLost},
		{"", "Session found in different project: /x", ReasonSessionLost},
		{works + failed("the test says: session not found"), "", ReasonOther},
		{works + failed("You've hit your usage limit."), "", ReasonLimit},
		{failed("429"), "Rate limit reached", ReasonLimit},
		{failed("not signed in"), "", ReasonOther},
	} {
		out := Read(Claude, tc.output)
		if got := out.Reason(tc.beside); got != tc.want {
			t.Errorf("%s, beside it %q: reason %v, want %v", tc.output, tc.beside, got, tc.want)
		}
	}
}

// What a service has answered in JSON is no text for a person, and its type still tells why.
func TestRead_AnErrorInJSON(t *testing.T) {
	t.Parallel()
	for answer, want := range map[string]string{
		`API Error: 529 {"type":"error","error":{"type":"overloaded_error","message":"Overloaded"},"request_id":"req_1"}`: "API Error: 529 Overloaded",
		`{"message":"The model is gone."} Try again.`: "The model is gone. Try again.",
		`unexpected {"error":"gone"}`:                 `unexpected {"error":"gone"}`,
		`{"error":{"type":"gone"}}`:                   `{"error":{"type":"gone"}}`,
		`cannot read {{name}}`:                        `cannot read {{name}}`,
		"exit code 1":                                 "exit code 1",
	} {
		line, err := json.Marshal(map[string]any{"type": "result", "is_error": true, "result": answer}, jsonopt.Write)
		if err != nil {
			t.Fatal(err)
		}
		if got := Read(Claude, string(line)).Answer; got != want {
			t.Errorf("%s reads %q, want %q", answer, got, want)
		}
	}
	limit := Read(Claude, `{"type":"result","is_error":true,"result":"API Error: 429 {\"error\":{\"type\":\"rate_limit_error\",\"message\":\"Too many requests\"}}"}`)
	if got := limit.Reason(""); got != ReasonLimit {
		t.Errorf("a limit that only the type names has reason %v", got)
	}
}

// FuzzRead checks that no output breaks an adapter.
func FuzzRead(f *testing.F) {
	for _, seed := range []string{"", "{", "{}\n{}", "\x00{\"session_id\":\"x\"}", `{"type":"result","usage":{}}`, `{"type":"assistant","message":"text"}`, `{"type":"item.completed","item":[]}`} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, output string) {
		for _, id := range All() {
			if out := Read(id, output); out.Ended && !out.Read {
				t.Errorf("%s: a run that ended without an event: %+v", id, out)
			}
		}
	})
}

// What an agent thinks, and what a tool answers, is told while it happens, and the use of tokens
// says how many of them are thoughts.
func TestEvents_ThoughtsAndAnswersOfTools(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("0123456789 äöü\n", 1000)
	line := func(v any) string {
		raw, err := json.Marshal(v, jsonopt.Write)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	type object = map[string]any
	for _, tt := range []struct {
		name    string
		program ID
		line    string
		want    Event
	}{
		{"a thought that goes on", Claude, `{"type":"system","subtype":"thinking_tokens","estimated_tokens":249,"estimated_tokens_delta":199}`,
			Event{Kind: KindThinking, Tokens: 249}},
		{"the answer of a tool", Claude, `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":[{"type":"text","text":"ok\n\n"}]}]}}`,
			Event{Kind: KindToolCallEnd, Tool: &ToolCall{ID: "t1", Output: "ok"}}},
		{"one that failed", Claude, `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","is_error":true,"content":"no"}]}}`,
			Event{Kind: KindToolCallEnd, Tool: &ToolCall{ID: "t1", Error: "no"}}},
		{"the end of a run", Claude, `{"type":"result","result":"Done.","usage":{"output_tokens":360,"output_tokens_details":{"thinking_tokens":157}}}`,
			Event{Kind: KindResult, Text: "Done.", Usage: &Usage{OutputTokens: 360, ThinkingTokens: 157}}},
		{"a command", Codex, `{"type":"item.completed","item":{"id":"1","type":"command_execution","command":"ls","aggregated_output":"a.go\n","status":"completed"}}`,
			Event{Kind: KindToolCallEnd, Tool: &ToolCall{ID: "1", Name: "Bash", Input: []byte(`{"command":"ls"}`), Output: "a.go"}}},
		{"the end of a turn", Codex, `{"type":"turn.completed","usage":{"output_tokens":50,"reasoning_output_tokens":20}}`,
			Event{Kind: KindResult, StopReason: "end_turn", Usage: &Usage{OutputTokens: 50, ThinkingTokens: 20}}},
		{"a tool", OpenCode, `{"type":"tool_use","part":{"type":"tool","tool":"bash","callID":"c","state":{"status":"completed","input":{"command":"ls"},"output":"a.go\n"}}}`,
			Event{Kind: KindToolCallEnd, Tool: &ToolCall{ID: "c", Name: "Bash", Input: []byte(`{"command":"ls"}`), Output: "a.go"}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var written bytes.Buffer
			l := Listen(tt.program, &written)
			_, _ = l.Write([]byte(tt.line + "\n"))
			var got []string
			for e := range ReadEvents(written.Bytes()) {
				if e.Kind != KindSystemInit {
					got = append(got, line(e))
				}
			}
			if want := []string{line(tt.want)}; !slices.Equal(got, want) {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}

	// A long answer lacks its middle, at the end of a line.
	var written bytes.Buffer
	l := Listen(Claude, &written)
	_, _ = l.Write([]byte(line(object{"type": "user", "message": object{"content": []object{{"type": "tool_result", "tool_use_id": "t", "content": "first\n" + long + "last"}}}}) + "\n"))
	for e := range ReadEvents(written.Bytes()) {
		if e.Tool == nil {
			continue
		}
		lines := strings.Split(e.Tool.Output, "\n")
		odd := slices.DeleteFunc(slices.Clone(lines), func(s string) bool { return s == "0123456789 äöü" })
		if want := []string{"first", "…", "last"}; !slices.Equal(odd, want) || len(e.Tool.Output) > 4100 || len(lines) < 100 {
			t.Errorf("%d bytes in %d lines, and beside the whole ones %q", len(e.Tool.Output), len(lines), odd)
		}
	}
}

// What a program tells while it runs has a time, so that a person can see how long a step took.
// What is read from an output of earlier has none.
func TestFollow_EventsHaveTheirTime(t *testing.T) {
	t.Parallel()
	const line = `{"type":"assistant","message":{"content":[{"type":"text","text":"Hello."}]}}` + "\n"
	before := time.Now().UnixMilli()
	for name, listen := range map[string]func(ID, io.Writer) *Listener{"follow": Follow, "listen": Listen} {
		var written bytes.Buffer
		_, _ = listen(Claude, &written).Write([]byte(line))
		seen := 0
		for e := range ReadEvents(written.Bytes()) {
			seen++
			if timed := e.At >= before && e.At <= time.Now().UnixMilli(); timed != (name == "follow") {
				t.Errorf("%s: %s came at %d", name, e.Kind, e.At)
			}
		}
		if seen != 2 {
			t.Errorf("%s: %d events, want the begin and the text", name, seen)
		}
	}
}
