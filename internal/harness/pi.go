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
	Register(&piHarness{})
}

// piHarness adapts Armin Ronacher's Pi coding agent (the `pi` CLI from
// earendil-works/pi) to the canonical Harness contract. This is NOT
// Inflection's Pi chatbot; it is a local coding agent with a four-tool core
// (Read, Write, Edit, Bash).
//
// Pi's `--mode json` emits one JSON object per line: a `session` header,
// `agent_start` / `turn_start` lifecycle markers, `message_*` events,
// `tool_execution_*` events, and a terminal `agent_end` carrying the full
// message list. Token usage and the stop reason live on each assistant
// message (under `usage` / `stopReason`), not on a dedicated result event —
// so the terminal result is synthesized from the last assistant message in
// `agent_end`.
type piHarness struct{}

// ID returns harness.Pi.
func (piHarness) ID() ID { return Pi }

// Launch returns the arguments of pi for a request:
//
//	pi -p --mode json
//	   [--provider <name>] [--model <id>]
//	   [--session <id>]
//	   [--no-tools | --tools Read | --tools Read,Write,Edit]
//	   <prompt>          (positional, last; on the input with Permission Look | None)
//
// Pi's `-p` is a boolean ("print and exit"); the prompt is a positional
// argument after the flags, not the value of `-p`. Model selection uses a
// two-flag split: a "provider/model" Request.Model is cut on the first "/"
// into `--provider <provider> --model <model>`; a bare value (no "/") is
// passed as `--model` alone, letting pi resolve the provider itself.
func (piHarness) Launch(req Request) (Command, error) {
	argv := []string{"-p", "--mode", "json"}

	if req.Model != "" {
		if provider, model, ok := strings.Cut(req.Model, "/"); ok {
			argv = append(argv, "--provider", provider, "--model", model)
		} else {
			argv = append(argv, "--model", req.Model)
		}
	}
	if req.SessionID != "" {
		argv = append(argv, "--session", req.SessionID)
	}

	// Pi's four-tool core is Read, Write, Edit, Bash. ReadOnly restricts to
	// Read; Edit grants Read,Write,Edit (no Bash); Full leaves the default
	// (all four enabled) by omitting --tools.
	switch req.Permission {
	case PermissionNone:
		return Command{Args: append(argv, "--no-tools"), Input: strings.NewReader(req.Prompt)}, nil
	case PermissionLook:
		return Command{Args: append(argv, "--tools", "Read"), Input: strings.NewReader(req.Prompt)}, nil
	case PermissionReadOnly:
		argv = append(argv, "--tools", "Read")
	case PermissionEdit:
		argv = append(argv, "--tools", "Read,Write,Edit")
	case PermissionFull:
		// no --tools: all default tools enabled
	}

	// The prompt is positional and must come last.
	return Command{Args: append(argv, req.orGoOn())}, nil
}

// piBlock is a part of a message.
type piBlock struct {
	Type     string `json:"type"`
	Text     string `json:"text"`
	Thinking string `json:"thinking"`
}

// piUsage is what one answer of the model has used.
type piUsage struct {
	Input      int `json:"input"`
	Output     int `json:"output"`
	CacheRead  int `json:"cacheRead"`
	CacheWrite int `json:"cacheWrite"`
	Cost       struct {
		Total float64 `json:"total"`
	} `json:"cost"`
}

func (u piUsage) usage() Usage {
	return Usage{InputTokens: u.Input, OutputTokens: u.Output, CacheReadTokens: u.CacheRead, CacheCreationTokens: u.CacheWrite, CostUSD: u.Cost.Total}
}

// piMessage is the pi message envelope. Content is kept raw because its
// shape varies by role: assistant content is an array of typed blocks, while
// user content may be a plain string — decoding it eagerly into a typed slice
// would fail the whole line. Usage and StopReason are populated only for
// assistant messages.
type piMessage struct {
	Role       string         `json:"role"`
	Content    jsontext.Value `json:"content"`
	Usage      *piUsage       `json:"usage"`
	StopReason string         `json:"stopReason"`
	Error      string         `json:"errorMessage"`
	Model      string         `json:"model"`
}

// blocks returns the parts of a message. That of a person may be only a text.
func (m piMessage) blocks() []piBlock {
	var blocks []piBlock
	if json.Unmarshal(m.Content, &blocks, jsonopt.Read) != nil {
		return nil
	}
	return blocks
}

// piLine captures the fields harness.Pi sniffs from pi's --mode json output.
// Unknown fields are ignored.
type piLine struct {
	Type       string         `json:"type"`
	ID         string         `json:"id"`         // session header id
	ToolCallID string         `json:"toolCallId"` // tool_execution_* events
	ToolName   string         `json:"toolName"`
	Args       jsontext.Value `json:"args"`
	Result     jsontext.Value `json:"result"`
	IsError    bool           `json:"isError"`
	Message    *piMessage     `json:"message"`   // message_* events
	Messages   []piMessage    `json:"messages"`  // agent_end
	WillRetry  bool           `json:"willRetry"` // agent_end, when pi tries again by itself
}

// Events implements [Harness].
func (piHarness) Events(raw []byte) []Event {
	var line piLine
	if json.Unmarshal(raw, &line, jsonopt.Read) != nil {
		return nil
	}
	switch line.Type {
	case "session":
		return []Event{{Kind: KindSystemInit, SessionID: line.ID}}
	case "tool_execution_start":
		return []Event{{Kind: KindToolCallStart, Tool: &ToolCall{ID: line.ToolCallID, Name: line.ToolName, Input: line.Args}}}
	case "tool_execution_end":
		tool := &ToolCall{ID: line.ToolCallID, Name: line.ToolName}
		if line.IsError {
			tool.Error = cmp.Or(messageIn(line.Result), "failed")
		}
		return []Event{{Kind: KindToolCallEnd, Tool: tool}}
	case "message_end":
		if line.Message != nil && line.Message.Role == "assistant" {
			return piMessageEvents(*line.Message)
		}
	case "agent_end":
		if !line.WillRetry {
			return []Event{piResult(line.Messages)}
		}
	}
	return nil
}

// piMessageEvents returns what the agent thinks and says in a message, and what the message
// has used. The tools in it have lines of their own.
func piMessageEvents(msg piMessage) []Event {
	var events []Event
	for _, block := range msg.blocks() {
		switch {
		case block.Type == "text" && block.Text != "":
			events = append(events, Event{Kind: KindAssistantText, Text: block.Text, Model: msg.Model})
		case block.Type == "thinking" && block.Thinking != "":
			events = append(events, Event{Kind: KindThinking, Text: block.Thinking, Model: msg.Model})
		}
	}
	if msg.Usage != nil {
		events = append(events, Event{Usage: new(msg.Usage.usage())})
	}
	return events
}

// piResult returns the end of a run from its messages: the last one of the agent has the
// answer, and each says what it has used.
func piResult(messages []piMessage) Event {
	e := Event{Kind: KindResult}
	var used Usage
	for _, msg := range messages {
		if msg.Role != "assistant" {
			continue
		}
		var text strings.Builder
		for _, block := range msg.blocks() {
			if block.Type == "text" {
				text.WriteString(block.Text)
			}
		}
		e.Kind, e.Text, e.StopReason = KindResult, text.String(), msg.StopReason
		if msg.StopReason == "error" || msg.StopReason == "aborted" {
			e.Kind, e.Text = KindError, cmp.Or(msg.Error, e.Text)
		}
		if u := msg.Usage; u != nil {
			used = used.plus(u.usage())
			e.Usage = &used
		}
	}
	return e
}

// Program implements [Harness].
func (piHarness) Program() Program {
	return Program{
		Name: "Pi", Command: "pi", Setting: "WALLFACER_HOST_PI_BINARY",
		Install: "npm i -g @earendil-works/pi-coding-agent",
	}
}

// Can implements [Harness].
func (piHarness) Can() Abilities { return Abilities{Resume: true, Toolless: true, Works: true} }
