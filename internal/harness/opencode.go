// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"cmp"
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
// line of the type "result" that it gives is what Events reads as the end of the run.
type openCodeHarness struct{}

// ID returns harness.OpenCode.
func (openCodeHarness) ID() ID { return OpenCode }

// Launch returns the arguments of opencode for a request:
//
//	opencode run --format json
//	             [--dir <cwd>] [--model <provider/model>] [--session <id>]
//	             [--agent plan]                     (Permission ReadOnly | Look | None)
//	             [--dangerously-skip-permissions]   (Permission Edit | Full)
//	             <prompt>                           (on the input with Permission Look | None)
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
	case PermissionReadOnly, PermissionLook, PermissionNone:
		argv = append(argv, "--agent", "plan")
	case PermissionEdit, PermissionFull:
		argv = append(argv, "--dangerously-skip-permissions")
	}
	if req.Permission <= PermissionLook {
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

func (t *openCodeTokens) usage(cost float64) *Usage {
	if t == nil {
		return &Usage{CostUSD: cost}
	}
	return &Usage{InputTokens: t.Input, OutputTokens: t.Output, CacheReadTokens: t.Cache.Read, CacheCreationTokens: t.Cache.Write, CostUSD: cost}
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
	Cost   float64            `json:"cost"` // of a request to the model, on its end
	Tokens *openCodeTokens    `json:"tokens"`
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

// Events implements [Harness].
func (openCodeHarness) Events(raw []byte) []Event {
	var line openCodeLine
	if json.Unmarshal(raw, &line, jsonopt.Read) != nil {
		return nil
	}
	e := Event{SessionID: line.SessionID}
	part := openCodePart{}
	if line.Part != nil {
		part = *line.Part
	}
	switch line.Type {
	case "step_start":
		// No line begins a run, and each request to the model begins with this one.
		return []Event{e}
	case "step_finish":
		e.Usage = part.Tokens.usage(part.Cost)
	case "text":
		e.Kind, e.Text = KindAssistantText, part.Text
	case "reasoning":
		e.Kind, e.Text = KindThinking, part.Text
	case "tool_use":
		e.Kind, e.Tool = KindToolCallEnd, &ToolCall{ID: part.CallID, Name: part.Tool}
		if state := part.State; state != nil {
			e.Tool.Input, e.Tool.Error, e.Tool.Output = state.Input, state.Error, answered(state.Output)
			if state.Status == "pending" || state.Status == "running" {
				e.Kind = KindToolCallStart
			}
		}
	case "error":
		e.Kind = KindError
		if line.Error != nil {
			e.Subtype, e.Text = line.Error.Name, messageIn(line.Error.Data)
		}
	case "result": // of the report
		e.Kind, e.Text, e.StopReason = KindResult, line.Result, cmp.Or(line.StopReason, "end_turn")
		if line.IsError {
			e.Kind = KindError
		}
		if line.Usage != nil || line.Cost != 0 {
			e.Usage = line.Usage.usage(line.Cost)
		}
	}
	return []Event{e}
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
