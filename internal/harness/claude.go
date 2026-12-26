// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"encoding/json/v2"
	"io"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

func init() {
	Register(&claudeHarness{})
}

// claudeHarness adapts the `claude` CLI to the canonical Harness contract.
type claudeHarness struct{}

// ID returns harness.Claude.
func (claudeHarness) ID() ID { return Claude }

// Launch returns the arguments of claude for a request. The argv shape is:
//
//	claude --dangerously-skip-permissions
//	       -p <prompt> --verbose --output-format stream-json
//	       [--model <model>] [--resume <session> [--fork-session]]
//	       [--disallowedTools Write,Edit,…]   (Permission ReadOnly)
//
// With PermissionNone it begins with -p --tools "" --strict-mcp-config, and the
// prompt is on the input. An agent that only reads keeps the shell, with which it could
// still write: nothing but its own tools for files is taken away. In a copy of a session it
// has no shell either, because that works in the folder of the task.
//
// The `--dangerously-skip-permissions` flag is required when claude runs in a
// piped non-TTY context: without it claude waits for interactive permission
// prompts and buffers all stream-json output until the task ends.
func (claudeHarness) Launch(req Request) (Command, error) {
	argv := []string{"--dangerously-skip-permissions", "-p", req.Prompt}
	var input io.Reader
	if req.Permission == PermissionNone {
		argv, input = []string{"-p", "--tools", "", "--strict-mcp-config"}, strings.NewReader(req.Prompt)
	}
	argv = append(argv, "--verbose", "--output-format", "stream-json")
	if req.Model != "" {
		argv = append(argv, "--model", req.Model)
	}
	if req.SessionID != "" {
		argv = append(argv, "--resume", req.SessionID)
	}
	kept := "Write,Edit,MultiEdit,NotebookEdit"
	if req.SessionID != "" && req.Fork {
		argv, kept = append(argv, "--fork-session"), kept+",Bash"
	}
	if req.Permission == PermissionReadOnly {
		argv = append(argv, "--disallowedTools", kept)
	}
	return Command{Args: argv, Input: input}, nil
}

// claudeResultLine is the subset of claude's terminal stream-json object
// that downstream consumers act on.
type claudeResultLine struct {
	Result       string       `json:"result"`
	Errors       []string     `json:"errors"` // in place of a result when the run failed
	SessionID    string       `json:"session_id"`
	ThreadID     string       `json:"thread_id"`
	StopReason   string       `json:"stop_reason"`
	Subtype      string       `json:"subtype"`
	IsError      bool         `json:"is_error"`
	TotalCostUSD float64      `json:"total_cost_usd"`
	Usage        *claudeUsage `json:"usage,omitzero"`
}

type claudeUsage struct {
	InputTokens              int `json:"input_tokens"`
	OutputTokens             int `json:"output_tokens"`
	CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
	CacheReadInputTokens     int `json:"cache_read_input_tokens"`
}

// claudeStreamLine is the discriminator for non-terminal stream-json
// events. Every line carries the session. The model is
// reported in two shapes: the system/init line carries it top-level
// (`model`, including a context-window variant suffix such as "[1m]"),
// while each assistant line carries the per-turn model nested under
// `message.model`.
type claudeStreamLine struct {
	Type      string `json:"type"`
	Subtype   string `json:"subtype"`
	SessionID string `json:"session_id"`
	Model     string `json:"model"`
	Message   *struct {
		Model string `json:"model"`
	} `json:"message"`
}

// ParseEvent maps one NDJSON line of claude output to a canonical Event.
// Lines that do not match a known schema yield Event{Kind: KindUnknown}.
func (claudeHarness) ParseEvent(raw []byte) (Event, error) {
	var evt Event

	var line claudeStreamLine
	if err := json.Unmarshal(raw, &line, jsonopt.Read); err != nil {
		//nolint:nilerr // a line that does not parse is an unknown event
		return evt, nil
	}

	evt.SessionID = line.SessionID

	switch line.Type {
	case "system":
		evt.Kind = KindSystemInit
		evt.Model = line.Model
		return evt, nil
	case "assistant":
		evt.Kind = KindAssistantText
		if line.Message != nil {
			evt.Model = line.Message.Model
		}
		return evt, nil
	case "user":
		evt.Kind = KindUserResult
		return evt, nil
	case "", "result":
	default:
		// A kind of line that is not read here, such as rate_limit_event. It
		// carries the session too, and must not pass for a result.
		return evt, nil
	}

	// Terminal result line: claude emits it either typeless or with
	// type:"result". Key on the line shape, not on a non-empty result —
	// the waiting / test-run states carry an empty result with an empty
	// stop_reason and must still be recognized as the terminal event.
	var res claudeResultLine
	if err := json.Unmarshal(raw, &res, jsonopt.Read); err != nil {
		//nolint:nilerr // a line that does not parse is an unknown event
		return evt, nil
	}
	if line.Type != "result" && res.SessionID == "" && res.StopReason == "" &&
		res.Result == "" && !res.IsError && res.Usage == nil {
		// A typeless line with none of the result fields is not a claude
		// result envelope (e.g. a stray object); leave it KindUnknown.
		return evt, nil
	}
	evt.Kind = KindResult
	if evt.SessionID == "" {
		evt.SessionID = res.ThreadID
	}
	evt.StopReason = res.StopReason
	evt.Subtype = res.Subtype
	evt.Text = res.Result
	if evt.Text == "" {
		evt.Text = strings.Join(res.Errors, "\n")
	}
	// total_cost_usd is a top-level field independent of the token usage
	// object; surface it even when usage is absent so cost-budget
	// accounting still sees it.
	if res.Usage != nil || res.TotalCostUSD != 0 {
		evt.Usage = &Usage{CostUSD: res.TotalCostUSD}
		if res.Usage != nil {
			evt.Usage.InputTokens = res.Usage.InputTokens
			evt.Usage.OutputTokens = res.Usage.OutputTokens
			evt.Usage.CacheCreationTokens = res.Usage.CacheCreationInputTokens
			evt.Usage.CacheReadTokens = res.Usage.CacheReadInputTokens
		}
	}
	if res.IsError {
		evt.Kind = KindError
	}
	return evt, nil
}

// Program implements [Harness].
func (claudeHarness) Program() Program {
	return Program{
		Name: "Claude Code", Command: "claude", Setting: "WALLFACER_HOST_CLAUDE_BINARY",
		Install: "npm i -g @anthropic-ai/claude-code",
	}
}

// Can implements [Harness]: --tools "" leaves no tool, and --strict-mcp-config no server of
// tools.
func (claudeHarness) Can() Abilities {
	return Abilities{Resume: true, Fork: true, Toolless: true, Works: true}
}
