// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"maps"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// cursorLine is a line of cursor-agent, the CLI that Cursor had until it became a part of Grok
// Build. Nothing starts it any more. What it has printed is still in the tasks of earlier
// versions, which are read when they are brought into the present form.
type cursorLine struct {
	Type      string         `json:"type"`
	Subtype   string         `json:"subtype"`
	SessionID string         `json:"session_id"`
	CallID    string         `json:"call_id"`
	ToolCall  jsontext.Value `json:"tool_call"`
	Result    string         `json:"result"`
	IsError   bool           `json:"is_error"`
	Message   struct {
		Role string `json:"role"`
	} `json:"message"`
	Usage struct {
		InputTokens      *int `json:"inputTokens,case:strict"` // Grok Build writes input_tokens
		OutputTokens     int  `json:"outputTokens"`
		CacheReadTokens  int  `json:"cacheReadTokens"`
		CacheWriteTokens int  `json:"cacheWriteTokens"`
	} `json:"usage"`
}

// cursorEvent reads a line of cursor-agent. ok is false for one that Grok Build writes in the
// same way. What differs is the use of a tool, the last line, and that the prompt is repeated.
func cursorEvent(raw []byte) (e Event, ok bool) {
	var line cursorLine
	if json.Unmarshal(raw, &line, jsonopt.Read) != nil {
		return Event{}, false
	}
	e.SessionID = line.SessionID
	switch used := line.Usage; {
	case line.Type == "user" && line.Message.Role == "user" && !strings.Contains(string(raw), `"tool_result"`):
	case line.Type == "tool_call":
		e.Kind, e.Tool = KindToolCallStart, cursorTool(line.ToolCall)
		e.Tool.ID = line.CallID
		if line.Subtype == "completed" {
			e.Kind = KindToolCallEnd
		}
	case line.Type == "result" && used.InputTokens != nil:
		e.Kind, e.Subtype, e.Text = KindResult, line.Subtype, line.Result
		if line.IsError {
			e.Kind = KindError
		}
		e.Usage = &Usage{
			InputTokens: *used.InputTokens, OutputTokens: used.OutputTokens,
			CacheReadTokens: used.CacheReadTokens, CacheCreationTokens: used.CacheWriteTokens,
		}
	default:
		return Event{}, false
	}
	return e, true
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
