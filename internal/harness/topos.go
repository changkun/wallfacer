// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

func init() {
	Register(&toposHarness{})
}

// ErrInProcess is returned by the Launch of an in-process harness to signal that
// it has no subprocess argv: the caller must drive it through the in-process
// execution seam ([latere.ai/x/wallfacer/internal/inprocess]) rather than the executor.
var ErrInProcess = errors.New("harness: in-process harness has no argv; drive it through the in-process seam")

// InProcess reports whether id names a harness that runs in-process rather than
// as a subprocess. The runner consults this to choose the in-process execution
// path over Launch and the executor.
func InProcess(id ID) bool {
	h, ok := Lookup(id)
	return ok && h.Program().Command == ""
}

// ToposCredentialRequired is the one user-facing sentence for an in-process run
// that has no model credential. The runner stores it as the result of the task
// it refuses.
const ToposCredentialRequired = "This needs an API key for Claude: add one in Settings > Models."

// toposHarness is the native, in-process latere.ai harness. It is a registry
// citizen so the config/UI selector, default resolution, and per-task pinning
// treat it uniformly with the CLI harnesses; its actual execution is handled
// in-process by the runner via internal/inprocess, not by the executor.
type toposHarness struct{}

// ID returns the Topos identifier.
func (toposHarness) ID() ID { return Topos }

// Launch returns ErrInProcess: Topos runs in-process and has no CLI argv.
// Callers must detect an in-process harness (see InProcess) and route it
// through the in-process seam instead of the subprocess executor.
func (toposHarness) Launch(Request) (Command, error) {
	return Command{}, ErrInProcess
}

// Events implements [Harness]. A line is an event of internal/inprocess.
func (toposHarness) Events(line []byte) []Event {
	var e struct {
		Name    string `json:"name"`
		Payload struct {
			Model string `json:"model"`
			Text  string `json:"text"`
			Tool  struct {
				ID    string         `json:"id"`
				Name  string         `json:"name"`
				Input jsontext.Value `json:"input"`
			} `json:"tool_call"`
			Error string `json:"error"`
			Usage struct {
				InputTokens      int   `json:"input_tokens"`
				OutputTokens     int   `json:"output_tokens"`
				CacheReadTokens  int   `json:"cache_read_tokens"`
				CacheWriteTokens int   `json:"cache_write_tokens"`
				CostUSDMicro     int64 `json:"cost_usd_micro"`
			} `json:"usage"`
			Request struct { // the names are those of its own package
				InputTokens      int
				OutputTokens     int
				CacheReadTokens  int
				CacheWriteTokens int
				CostUSDMicro     int64
			} `json:"turn_usage"`
		} `json:"payload"`
	}
	if json.Unmarshal(line, &e, jsonopt.Read) != nil {
		return nil
	}
	p := e.Payload
	tool := &ToolCall{ID: p.Tool.ID, Name: p.Tool.Name, Input: p.Tool.Input}
	switch e.Name {
	case "Begin":
		return []Event{{Kind: KindSystemInit, Model: p.Model}}
	case "AssistantMessage":
		if p.Text != "" { // an agent that only uses a tool says nothing
			return []Event{{Kind: KindAssistantText, Text: p.Text}}
		}
	case "PreToolUse":
		return []Event{{Kind: KindToolCallStart, Tool: tool}}
	case "PostToolUse", "PostToolUseFailure":
		tool.Error = p.Error
		return []Event{{Kind: KindToolCallEnd, Tool: tool}}
	case "Usage":
		return []Event{{Usage: &Usage{
			InputTokens: p.Request.InputTokens, OutputTokens: p.Request.OutputTokens,
			CacheReadTokens: p.Request.CacheReadTokens, CacheCreationTokens: p.Request.CacheWriteTokens,
			CostUSD: float64(p.Request.CostUSDMicro) / 1e6,
		}}}
	case "Result":
		return []Event{{Kind: KindResult, Text: p.Text, StopReason: "end_turn", Usage: &Usage{
			InputTokens: p.Usage.InputTokens, OutputTokens: p.Usage.OutputTokens,
			CacheReadTokens: p.Usage.CacheReadTokens, CacheCreationTokens: p.Usage.CacheWriteTokens,
			CostUSD: float64(p.Usage.CostUSDMicro) / 1e6,
		}}}
	}
	return nil
}

// Program implements [Harness].
func (toposHarness) Program() Program { return Program{Name: "Topos"} }

// Can implements [Harness]: a run in the server cannot be continued. Its agents have only the
// tools to read, to write and to run a command, so work goes to the program of an account when
// nobody has named this one.
func (toposHarness) Can() Abilities { return Abilities{Toolless: true} }
