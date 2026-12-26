// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

func init() {
	Register(&openCodeHarness{})
}

// openCodeHarness adapts the `opencode` CLI to the canonical Harness
// contract. opencode's `run --format json` mode emits NDJSON, one object per
// line, shaped {type, timestamp, sessionID, part?|error?}. Crucially it emits
// no terminal result event: the run loop simply breaks when the session goes
// idle. Its Report therefore gathers the final text and the use of tokens, and the
// line of the type "result" that it gives is what ParseEvent recognizes as KindResult.
type openCodeHarness struct{}

// ID returns harness.OpenCode.
func (openCodeHarness) ID() ID { return OpenCode }

// Launch returns the arguments of opencode for a request:
//
//	opencode run --format json
//	             [--dir <cwd>] [--model <provider/model>] [--session <id>]
//	             [--agent plan]                     (Permission ReadOnly | None)
//	             [--dangerously-skip-permissions]   (Permission Edit | Full)
//	             <prompt>                           (on the input with Permission None)
//
// The read-only "plan" agent maps ReadOnly; write modes auto-approve permissions
// so headless edits actually apply (without the flag opencode blocks on an
// interactive approval prompt and produces no commit).
//
// Note: opencode 1.17 has no `--mode build|plan` flag — build/plan are agents,
// selected via `--agent`. The default (build) agent is used for write modes.
func (openCodeHarness) Launch(req Request) (Command, error) {
	argv := []string{"run", "--format", "json"}
	if req.Cwd != "" {
		argv = append(argv, "--dir", req.Cwd)
	}
	if req.Model != "" {
		argv = append(argv, "--model", req.Model)
	}
	if req.SessionID != "" {
		argv = append(argv, "--session", req.SessionID)
	}
	switch req.Permission {
	case PermissionReadOnly, PermissionNone:
		argv = append(argv, "--agent", "plan")
	case PermissionEdit, PermissionFull:
		argv = append(argv, "--dangerously-skip-permissions")
	}
	if req.Permission == PermissionNone {
		return Command{Args: argv, Input: strings.NewReader(req.Prompt), Report: newOpenCodeReport()}, nil
	}
	return Command{Args: append(argv, req.orGoOn()), Report: newOpenCodeReport()}, nil
}

// openCodeTokens is opencode's token-accounting shape, carried on
// step-finish parts and on the synthesized result line's usage object.
type openCodeTokens struct {
	Input     int `json:"input"`
	Output    int `json:"output"`
	Reasoning int `json:"reasoning"`
	Cache     struct {
		Read  int `json:"read"`
		Write int `json:"write"`
	} `json:"cache"`
}

// openCodeToolState is the state object on a tool part. emit("tool_use") fires
// once the tool has completed or errored, so status is "completed" / "error"
// in practice; pending/running are handled defensively for schema drift.
type openCodeToolState struct {
	Status string         `json:"status"`
	Input  jsontext.Value `json:"input"`
	Output string         `json:"output"`
	Error  string         `json:"error"`
}

// openCodePart is the message part nested under a real opencode event line.
type openCodePart struct {
	Type   string             `json:"type"`
	Text   string             `json:"text"`
	Tool   string             `json:"tool"`
	CallID string             `json:"callID"`
	State  *openCodeToolState `json:"state"`
}

// openCodeError is the session error payload on an "error" event.
type openCodeError struct {
	Name string         `json:"name"`
	Data jsontext.Value `json:"data"`
}

// openCodeLine captures the fields harness.OpenCode sniffs from opencode's
// run --format json output. Top-level Type is the emit() type (text, reasoning,
// tool_use, step_start, step_finish, error). The synthesized terminal line
// uses Type "result" and carries Result / Usage / Cost / IsError at top level.
// Unknown fields are ignored.
type openCodeLine struct {
	Type       string          `json:"type"`
	SessionID  string          `json:"sessionID"`
	Part       *openCodePart   `json:"part"`
	Error      *openCodeError  `json:"error"`
	Result     string          `json:"result"`
	IsError    bool            `json:"is_error"`
	StopReason string          `json:"stop_reason"`
	Usage      *openCodeTokens `json:"usage"`
	Cost       float64         `json:"cost"`
}

// ParseEvent maps one NDJSON line of opencode output to a canonical Event.
// Recognized top-level types: text → KindAssistantText, reasoning →
// KindThinking, tool_use → KindToolCall{Start,End}, step_start → KindSystemInit, error →
// KindError, and the synthesized result → KindResult. Everything else
// (step_finish, future event types) yields KindUnknown.
func (openCodeHarness) ParseEvent(raw []byte) (Event, error) {
	var evt Event

	var line openCodeLine
	if err := json.Unmarshal(raw, &line, jsonopt.Read); err != nil {
		//nolint:nilerr // a line that does not parse is an unknown event
		return evt, nil
	}
	evt.SessionID = line.SessionID

	switch line.Type {
	case "text":
		evt.Kind = KindAssistantText
		if line.Part != nil {
			evt.Text = line.Part.Text
		}
	case "reasoning":
		// Thinking output, emitted on its own line. Surface it as KindThinking
		// carrying the reasoning text: the runner's last-text fallback keys on
		// KindAssistantText, so this never gets picked as the final answer, but
		// the transcript renderer can now show a reasoning row.
		evt.Kind = KindThinking
		if line.Part != nil {
			evt.Text = line.Part.Text
		}
	case "tool_use":
		tc := &ToolCall{}
		status := ""
		if line.Part != nil {
			tc.ID = line.Part.CallID
			tc.Name = line.Part.Tool
			if line.Part.State != nil {
				status = line.Part.State.Status
				tc.Input = line.Part.State.Input
				tc.Error = line.Part.State.Error
				if line.Part.State.Output != "" {
					if out, err := json.Marshal(line.Part.State.Output, jsonopt.Write); err == nil {
						tc.Output = out
					}
				}
			}
		}
		evt.Tool = tc
		switch status {
		case "pending", "running":
			evt.Kind = KindToolCallStart
		default:
			evt.Kind = KindToolCallEnd
		}
	case "step_start":
		// opencode emits no session-start event carrying the id; the first
		// step_start is the earliest signal, so surface it as KindSystemInit
		// (it already carries sessionID) for the kill-before-result path.
		evt.Kind = KindSystemInit
	case "error":
		evt.Kind = KindError
		if line.Error != nil {
			evt.Subtype = line.Error.Name
			evt.Text = string(line.Error.Data)
		}
	case "result":
		// The record of the report (opencode
		// emits no native result event).
		evt.Kind = KindResult
		evt.StopReason = line.StopReason
		if evt.StopReason == "" {
			evt.StopReason = "end_turn"
		}
		evt.Text = line.Result
		if line.Usage != nil || line.Cost != 0 {
			u := &Usage{CostUSD: line.Cost}
			if line.Usage != nil {
				u.InputTokens = line.Usage.Input
				u.OutputTokens = line.Usage.Output
				u.CacheReadTokens = line.Usage.Cache.Read
				u.CacheCreationTokens = line.Usage.Cache.Write
			}
			evt.Usage = u
		}
		if line.IsError {
			evt.Kind = KindError
		}
	}
	return evt, nil
}

// Program implements [Harness].
func (openCodeHarness) Program() Program {
	return Program{
		Name: "OpenCode", Command: "opencode", Setting: "WALLFACER_HOST_OPENCODE_BINARY",
		Page: "https://opencode.ai/docs/",
	}
}

// Can implements [Harness]. The agent "plan" still reads files.
func (openCodeHarness) Can() Abilities { return Abilities{Resume: true, Works: true} }
