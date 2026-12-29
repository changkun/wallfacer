// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"
	"maps"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

func init() {
	Register(&cursorHarness{})
}

// cursorHarness adapts the `cursor-agent` CLI to the canonical Harness
// contract. Cursor emits Claude-style stream-json natively (a terminal
// `result` event carries session id, final text, and usage), so it needs
// none of codex's output-last-message wrapping.
type cursorHarness struct{}

// ID returns harness.Cursor.
func (cursorHarness) ID() ID { return Cursor }

// Launch returns the arguments of cursor-agent for a request:
//
//	cursor-agent -p <prompt> --output-format stream-json --sandbox enabled
//	             [--workspace <cwd>] [--model <m>] [--resume <sid>]
//	             [--force --trust --approve-mcps]   (Permission Full)
//	             [--mode agent --force]             (Permission Edit)
//	             [--mode plan]                      (Permission ReadOnly)
//	             [--mode ask --trust]               (Permission Look | None)
//
// `--force` is mandatory for headless edits:
// without it cursor only *proposes* edits and exits without writing, so it
// is injected for both Edit and Full permission. `--sandbox enabled`
// matches cursor's default OS sandbox. With PermissionLook and None the prompt
// is on the input; `--trust` keeps the CLI from asking about a folder it has not seen.
func (cursorHarness) Launch(req Request) (Command, error) {
	argv := []string{"-p"}
	var input io.Reader
	if req.Permission <= PermissionLook {
		input = strings.NewReader(req.Prompt)
	} else {
		argv = append(argv, req.orGoOn())
	}
	argv = append(argv, "--output-format", "stream-json", "--sandbox", "enabled")
	if req.Cwd != "" {
		argv = append(argv, "--workspace", req.Cwd)
	}
	if req.Model != "" {
		argv = append(argv, "--model", req.Model)
	}
	if req.SessionID != "" {
		argv = append(argv, "--resume", req.SessionID)
	}

	switch req.Permission {
	case PermissionFull:
		argv = append(argv, "--force", "--trust", "--approve-mcps")
	case PermissionEdit:
		// Default agent mode applies edits, but only with --force; without
		// it cursor proposes edits and exits without writing.
		argv = append(argv, "--mode", "agent", "--force")
	case PermissionReadOnly:
		argv = append(argv, "--mode", "plan")
	case PermissionLook, PermissionNone:
		argv = append(argv, "--mode", "ask", "--trust")
	}

	return Command{Args: argv, Input: input}, nil
}

// cursorContent is one block of a cursor message's content array.
type cursorContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// cursorMessage is the message envelope cursor wraps user/assistant text in,
// mirroring the Anthropic SDK content-block shape.
type cursorMessage struct {
	Role    string          `json:"role"`
	Content []cursorContent `json:"content"`
}

// cursorUsage is the token accounting on cursor's terminal result event.
// Field names are camelCase; cost is not surfaced.
type cursorUsage struct {
	InputTokens      int `json:"inputTokens"`
	OutputTokens     int `json:"outputTokens"`
	CacheReadTokens  int `json:"cacheReadTokens"`
	CacheWriteTokens int `json:"cacheWriteTokens"`
}

// cursorLine captures the fields harness.Cursor sniffs from cursor-agent's
// stream-json output. Unknown fields are ignored.
type cursorLine struct {
	Type      string         `json:"type"`
	Subtype   string         `json:"subtype"`
	SessionID string         `json:"session_id"`
	CallID    string         `json:"call_id"`
	Message   *cursorMessage `json:"message"`
	ToolCall  jsontext.Value `json:"tool_call"`
	Result    string         `json:"result"`
	IsError   bool           `json:"is_error"`
	Usage     *cursorUsage   `json:"usage"`
}

// Events implements [Harness].
func (cursorHarness) Events(raw []byte) []Event {
	var line cursorLine
	if json.Unmarshal(raw, &line, jsonopt.Read) != nil {
		return nil
	}
	e := Event{SessionID: line.SessionID}
	switch line.Type {
	case "system":
		e.Kind = KindSystemInit
	case "assistant":
		e.Kind, e.Text = KindAssistantText, cursorText(line.Message)
	case "tool_call":
		e.Kind, e.Tool = KindToolCallStart, cursorTool(line.ToolCall)
		e.Tool.ID = line.CallID
		if line.Subtype == "completed" {
			e.Kind = KindToolCallEnd
		}
	case "result":
		e.Kind, e.Subtype, e.Text = KindResult, line.Subtype, line.Result
		if line.IsError {
			e.Kind = KindError
		}
		if u := line.Usage; u != nil {
			e.Usage = &Usage{
				InputTokens: u.InputTokens, OutputTokens: u.OutputTokens,
				CacheReadTokens: u.CacheReadTokens, CacheCreationTokens: u.CacheWriteTokens,
			}
		}
	}
	return []Event{e}
}

// cursorText concatenates the text blocks of a cursor message.
func cursorText(msg *cursorMessage) string {
	if msg == nil {
		return ""
	}
	var b strings.Builder
	for _, c := range msg.Content {
		if c.Type == "text" {
			b.WriteString(c.Text)
		}
	}
	return b.String()
}

// cursorTool reads the use of a tool. Cursor puts it under a key that names the tool,
// "shellToolCall" for one, between others that say something about the use.
func cursorTool(raw jsontext.Value) *ToolCall {
	var parts map[string]jsontext.Value
	if json.Unmarshal(raw, &parts, jsonopt.Read) != nil {
		return &ToolCall{Input: raw}
	}
	names := slices.Sorted(maps.Keys(parts))
	key := ""
	if i := slices.IndexFunc(names, func(k string) bool { return strings.HasSuffix(k, "ToolCall") }); i >= 0 {
		key = names[i]
	} else if i := slices.IndexFunc(names, func(k string) bool {
		return k != "toolCallId" && k != "hookAdditionalContexts" && k != "description"
	}); i >= 0 {
		key = names[i]
	}
	var use struct {
		Args   jsontext.Value            `json:"args"`
		Result map[string]jsontext.Value `json:"result"` // under "success", or under a name for what went wrong
	}
	tool := &ToolCall{Name: strings.TrimSuffix(key, "ToolCall"), Input: raw}
	if json.Unmarshal(parts[key], &use, jsonopt.Read) != nil {
		return tool
	}
	if use.Args != nil {
		tool.Input = use.Args
	}
	if _, ok := use.Result["success"]; !ok {
		for name, fault := range use.Result {
			tool.Error = cmp.Or(messageIn(fault), name)
		}
	}
	return tool
}

// Program implements [Harness].
func (cursorHarness) Program() Program {
	return Program{
		Name: "Cursor CLI", Command: "cursor-agent", Setting: "WALLFACER_HOST_CURSOR_BINARY",
		Page: "https://cursor.com/docs/cli",
	}
}

// Can implements [Harness]. The mode "ask" still searches and reads files.
func (cursorHarness) Can() Abilities { return Abilities{Resume: true, Works: true} }
