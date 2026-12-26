// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

func init() {
	Register(&codexHarness{})
}

// codexHarness adapts the `codex` CLI to the canonical Harness contract.
type codexHarness struct{}

// ID returns harness.Codex.
func (codexHarness) ID() ID { return Codex }

// Launch returns the arguments of codex for a request:
//
//	codex exec --sandbox workspace-write|read-only --skip-git-repo-check
//	           --json --color never
//	           [--add-dir <folder>]... [--model <model>]
//	           --output-last-message <file> <prompt>|-
//
// The sandbox lets the agent write into its working folder, the temporary
// folder and the ones that are added. With PermissionReadOnly and PermissionNone it lets
// it write nowhere. With the latter "-" stands for the prompt, which is on the input.
//
// SessionID is ignored because
// codex exec does not support session resume via a stable flag.
func (codexHarness) Launch(req Request) (Command, error) {
	sandbox, prompt := "workspace-write", req.Prompt
	if req.Permission <= PermissionReadOnly {
		sandbox = "read-only"
	}
	var input io.Reader
	if req.Permission == PermissionNone {
		prompt, input = "-", strings.NewReader(req.Prompt)
	}
	argv := []string{
		"exec",
		"--sandbox", sandbox,
		"--skip-git-repo-check",
		"--json",
		"--color", "never",
	}
	for _, dir := range req.Writable {
		argv = append(argv, "--add-dir", dir)
	}
	if req.Model != "" {
		argv = append(argv, "--model", req.Model)
	}
	report, err := newCodexReport()
	if err != nil {
		return Command{}, err
	}
	return Command{Args: append(argv, "--output-last-message", report.lastMessageFile(), prompt), Input: input, Report: report}, nil
}

type codexUsageLine struct {
	InputTokens              int `json:"input_tokens"`
	OutputTokens             int `json:"output_tokens"`
	CacheReadInputTokens     int `json:"cache_read_input_tokens"`
	CachedInputTokens        int `json:"cached_input_tokens"`
	CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
}

// codexEventLine captures the fields harness.Codex sniffs from codex's
// native JSON event stream. Unknown fields are ignored.
//
// It also carries the top-level claude-shaped result fields (Result,
// IsError, Subtype) so the parser can recognize the normalized result
// envelope that its report gives (codex's final assistant message lives
// in --output-last-message, not in the event stream) without a separate
// claude-shaped decode pass.
type codexEventLine struct {
	Type         string          `json:"type"`
	SessionID    string          `json:"session_id,omitempty"`
	ThreadID     string          `json:"thread_id,omitempty"`
	StopReason   string          `json:"stop_reason,omitempty"`
	TotalCostUSD *float64        `json:"total_cost_usd,omitzero"`
	Usage        *codexUsageLine `json:"usage,omitzero"`
	Result       string          `json:"result,omitempty"`
	IsError      bool            `json:"is_error,omitzero"`
	Subtype      string          `json:"subtype,omitempty"`
	Item         jsontext.Value  `json:"item,omitzero"`
}

// codexItem is the nested object on an item.* event. Codex's exec --json
// stream wraps every thread item as {"type":"item.completed","item":{...}};
// the item's own "type" field discriminates the kind (agent_message,
// reasoning, command_execution, file_change, mcp_tool_call, web_search,
// todo_list, error). See takopi.dev's exec-json cheatsheet and
// openai/codex codex-rs.
type codexItem struct {
	ID               string `json:"id"`
	Type             string `json:"type"`
	Text             string `json:"text"`
	Command          string `json:"command"`
	AggregatedOutput string `json:"aggregated_output"`
	ExitCode         *int   `json:"exit_code"`
	Status           string `json:"status"`
}

// ParseEvent maps one NDJSON line of codex output to a canonical Event.
// Codex emits dot-namespaced event types (thread.*, turn.*, item.*); this
// adapter recognizes the high-leverage ones, plus the normalized result
// envelope that its report gives (a typeless line carrying the final
// message text from --output-last-message). Unrecognised lines fall
// through to KindUnknown.
func (codexHarness) ParseEvent(raw []byte) (Event, error) {
	var evt Event

	var line codexEventLine
	if err := json.Unmarshal(raw, &line, jsonopt.Read); err != nil {
		//nolint:nilerr // a line that does not parse is an unknown event
		return evt, nil
	}

	if line.SessionID != "" {
		evt.SessionID = line.SessionID
	} else if line.ThreadID != "" {
		evt.SessionID = line.ThreadID
	}

	usageFrom := func() *Usage {
		// total_cost_usd is independent of the token usage object; surface
		// a Usage carrying cost even when token counts are absent.
		if line.Usage == nil && line.TotalCostUSD == nil {
			return nil
		}
		u := &Usage{}
		if line.Usage != nil {
			cacheRead := line.Usage.CacheReadInputTokens
			if cacheRead == 0 {
				cacheRead = line.Usage.CachedInputTokens
			}
			u.InputTokens = line.Usage.InputTokens
			u.OutputTokens = line.Usage.OutputTokens
			u.CacheCreationTokens = line.Usage.CacheCreationInputTokens
			u.CacheReadTokens = cacheRead
		}
		if line.TotalCostUSD != nil {
			u.CostUSD = *line.TotalCostUSD
		}
		return u
	}

	switch {
	case line.Type == "thread.started":
		evt.Kind = KindSystemInit
	case line.Type == "turn.completed":
		evt.Kind = KindResult
		evt.StopReason = line.StopReason
		if evt.StopReason == "" {
			evt.StopReason = "end_turn"
		}
		evt.Text = line.Result
		evt.Subtype = line.Subtype
		evt.Usage = usageFrom()
		if line.IsError {
			evt.Kind = KindError
		}
	case strings.HasPrefix(line.Type, "item."):
		// Items cover assistant messages, reasoning, command executions, file
		// changes, etc. Key on item.completed so each item yields exactly one
		// event (item.started / item.updated are intermediate and left
		// KindUnknown). codexParseItem fills evt from the nested item.
		if line.Type == "item.completed" {
			codexParseItem(&evt, line.Item)
		}
	case line.Type == "turn.failed" || line.Type == "error":
		evt.Kind = KindError
	case line.Type == "result" || (line.Type == "" &&
		(line.Result != "" || line.StopReason != "" || line.SessionID != "" || line.IsError)):
		// Normalized result envelope (claude-shaped, typeless or
		// type:"result") given by the report with the final
		// message recovered from --output-last-message. Recognized so the
		// codex harness owns parsing of its own normalized output.
		evt.Kind = KindResult
		evt.StopReason = line.StopReason
		evt.Text = line.Result
		evt.Subtype = line.Subtype
		evt.Usage = usageFrom()
		if line.IsError {
			evt.Kind = KindError
		}
	}
	return evt, nil
}

// codexParseItem fills evt from the nested item of an item.completed event.
// One item → one canonical Event:
//   - agent_message → KindAssistantText (item.text)
//   - reasoning     → KindThinking (item.text)
//   - command_execution → KindToolCallEnd (command as input, aggregated_output
//     as output, an error when status=="failed")
//   - file_change / mcp_tool_call / web_search → KindToolCallEnd with the raw
//     item as the call detail (generic v1 — no per-subtype summary)
//   - error → KindError
//
// An unrecognised item with text degrades to assistant text; otherwise it is
// left KindUnknown (dropped from the normalized view).
func codexParseItem(evt *Event, rawItem jsontext.Value) {
	var it codexItem
	if err := json.Unmarshal(rawItem, &it, jsonopt.Read); err != nil {
		return
	}
	switch it.Type {
	case "agent_message":
		evt.Kind = KindAssistantText
		evt.Text = it.Text
	case "reasoning":
		evt.Kind = KindThinking
		evt.Text = it.Text
	case "command_execution":
		evt.Kind = KindToolCallEnd
		tc := &ToolCall{ID: it.ID, Name: "shell"}
		if input, err := json.Marshal(map[string]string{"command": it.Command}, jsonopt.Write); err == nil {
			tc.Input = input
		}
		if it.AggregatedOutput != "" {
			if out, err := json.Marshal(it.AggregatedOutput, jsonopt.Write); err == nil {
				tc.Output = out
			}
		}
		if it.Status == "failed" {
			if it.AggregatedOutput != "" {
				tc.Error = it.AggregatedOutput
			} else {
				tc.Error = "command failed"
			}
		}
		evt.Tool = tc
	case "file_change", "mcp_tool_call", "web_search":
		evt.Kind = KindToolCallEnd
		evt.Tool = &ToolCall{ID: it.ID, Name: it.Type, Input: rawItem}
	case "error":
		evt.Kind = KindError
		evt.Text = it.Text
	default:
		if it.Text != "" {
			evt.Kind = KindAssistantText
			evt.Text = it.Text
		}
	}
}

// Program implements [Harness].
func (codexHarness) Program() Program {
	return Program{
		Name: "Codex", Command: "codex", Setting: "WALLFACER_HOST_CODEX_BINARY",
		Install: "npm i -g @openai/codex",
	}
}

// Can implements [Harness]: codex exec cannot continue a session, and codex can only be
// kept from writing.
func (codexHarness) Can() Abilities { return Abilities{Works: true} }
