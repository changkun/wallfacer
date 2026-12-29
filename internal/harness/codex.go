// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"strconv"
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
//	           [--add-dir <folder>]... [--model <model>] [--config openai_base_url=<address>]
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
	if req.Address != "" {
		argv = append(argv, "--config", "openai_base_url="+strconv.Quote(req.Address))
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
	ReasoningOutputTokens    int `json:"reasoning_output_tokens"`
	CacheReadInputTokens     int `json:"cache_read_input_tokens"`
	CachedInputTokens        int `json:"cached_input_tokens"`
	CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
}

// codexLine is one line of the output, or the record of the report.
type codexLine struct {
	Type         string          `json:"type"`
	SessionID    string          `json:"session_id"`
	ThreadID     string          `json:"thread_id"`
	StopReason   string          `json:"stop_reason"`
	TotalCostUSD float64         `json:"total_cost_usd"`
	Usage        *codexUsageLine `json:"usage,omitzero"`
	Result       string          `json:"result"` // of the report
	IsError      bool            `json:"is_error"`
	Subtype      string          `json:"subtype"`
	Message      string          `json:"message"` // of an "error"
	Error        jsontext.Value  `json:"error"`   // of a "turn.failed"
	Item         *codexItem      `json:"item"`
}

// codexItem is a part of the work, which has a line when it starts and one when it is complete.
type codexItem struct {
	ID               string           `json:"id"`
	Type             string           `json:"type"`
	Text             string           `json:"text"`
	Message          string           `json:"message"` // of an "error"
	Command          string           `json:"command"`
	AggregatedOutput string           `json:"aggregated_output"`
	Status           string           `json:"status"`
	Query            string           `json:"query"`
	Tool             string           `json:"tool"`
	Arguments        jsontext.Value   `json:"arguments"`
	Error            jsontext.Value   `json:"error"`
	Changes          []codexFileState `json:"changes"`
}

type codexFileState struct {
	Path string `json:"path"`
}

// Events implements [Harness].
func (codexHarness) Events(raw []byte) []Event {
	var line codexLine
	if json.Unmarshal(raw, &line, jsonopt.Read) != nil {
		return nil
	}
	e := Event{SessionID: cmp.Or(line.SessionID, line.ThreadID)}
	switch {
	case line.Type == "thread.started":
		e.Kind = KindSystemInit
	case line.Type == "item.started" || line.Type == "item.completed":
		if line.Item != nil {
			return line.Item.events(line.Type == "item.completed")
		}
	case line.Type == "turn.failed":
		e.Kind, e.Text = KindError, messageIn(line.Error)
	case line.Type == "error":
		e.Kind, e.Text = KindError, messageOf(line.Message)
	case line.Type == "turn.completed" || line.Type == "result",
		line.Type == "" && (line.Result != "" || line.StopReason != "" || e.SessionID != "" || line.IsError):
		e.Kind, e.Text, e.Subtype, e.StopReason = KindResult, line.Result, line.Subtype, line.StopReason
		if line.Type == "turn.completed" {
			e.StopReason = cmp.Or(e.StopReason, "end_turn")
		}
		if line.IsError {
			e.Kind = KindError
		}
		e.Usage = line.used()
	}
	return []Event{e}
}

// used returns what the run has used. Codex counts what came from the cache as a part of the
// input. The cost stands beside the tokens, and may come without them.
func (l codexLine) used() *Usage {
	if l.Usage == nil && l.TotalCostUSD == 0 {
		return nil
	}
	used := &Usage{CostUSD: l.TotalCostUSD}
	if u := l.Usage; u != nil {
		used.InputTokens = max(u.InputTokens-u.CachedInputTokens, 0)
		used.OutputTokens, used.ThinkingTokens = u.OutputTokens, u.ReasoningOutputTokens
		used.CacheReadTokens = cmp.Or(u.CacheReadInputTokens, u.CachedInputTokens)
		used.CacheCreationTokens = u.CacheCreationInputTokens
	}
	return used
}

// events returns what the item says when it starts, which is only something for a tool, or
// when it is complete.
func (it codexItem) events(complete bool) []Event {
	kind := KindToolCallStart
	if complete {
		kind = KindToolCallEnd
	}
	failed, output := "", ""
	switch {
	case complete && it.Status == "failed":
		failed = cmp.Or(messageIn(it.Error), it.AggregatedOutput, "failed")
	case complete:
		output = answered(it.AggregatedOutput)
	}
	switch it.Type {
	case "command_execution":
		return []Event{{Kind: kind, Tool: &ToolCall{ID: it.ID, Name: it.Type, Input: inputOf("command", bareCommand(it.Command)), Error: failed, Output: output}}}
	case "web_search":
		return []Event{{Kind: kind, Tool: &ToolCall{ID: it.ID, Name: it.Type, Input: inputOf("query", it.Query), Error: failed}}}
	case "mcp_tool_call":
		return []Event{{Kind: kind, Tool: &ToolCall{ID: it.ID, Name: cmp.Or(it.Tool, it.Type), Input: it.Arguments, Error: failed}}}
	case "file_change":
		var events []Event
		for i, change := range it.Changes {
			events = append(events, Event{Kind: kind, Tool: &ToolCall{
				ID: fmt.Sprintf("%s/%d", it.ID, i), Name: it.Type, Input: inputOf("file_path", change.Path), Error: failed,
			}})
		}
		return events
	}
	switch {
	case !complete:
		return nil
	case it.Type == "reasoning":
		return []Event{{Kind: KindThinking, Text: it.Text}}
	case it.Type == "error":
		return []Event{{Kind: KindError, Text: cmp.Or(it.Message, it.Text)}}
	case it.Text != "": // an agent_message, or something that is not known yet
		return []Event{{Kind: KindAssistantText, Text: it.Text}}
	}
	return nil
}

// bareCommand returns a command without the shell that codex runs it in.
func bareCommand(command string) string {
	command = strings.TrimSpace(command)
	for _, shell := range []string{"/bin/bash -lc ", "/bin/zsh -lc ", "bash -lc ", "zsh -lc "} {
		rest, ok := strings.CutPrefix(command, shell)
		if !ok {
			continue
		}
		rest = strings.TrimSpace(rest)
		for _, quote := range []string{"'", `"`} {
			if len(rest) >= 2 && strings.HasPrefix(rest, quote) && strings.HasSuffix(rest, quote) {
				return strings.NewReplacer(`\'`, "'", `\"`, `"`).Replace(rest[1 : len(rest)-1])
			}
		}
		return rest
	}
	return command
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
