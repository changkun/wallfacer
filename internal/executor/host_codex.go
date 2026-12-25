// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package executor

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// codexResult gathers the result of a codex run. Codex reports the session, the
// usage and the end of each turn as events, and writes its final message to a
// file of its own, which is therefore read here and added as a last
// turn.completed event that harness.Codex parses.
type codexResult struct {
	record  codexResultRecord
	dir     string // holds the file with the final message
	lines   bool   // codex printed something
	failure string // why the last turn failed
	failed  bool
}

// lastMessageFile is the file in dir that codex writes its final message to.
func (c *codexResult) lastMessageFile() string { return filepath.Join(c.dir, "last-message.txt") }

// newCodexResult creates the folder for the final message.
func newCodexResult() (*codexResult, error) {
	dir, err := os.MkdirTemp("", "wallfacer-codex-")
	if err != nil {
		return nil, fmt.Errorf("host backend: codex tmp dir: %w", err)
	}
	return &codexResult{dir: dir, record: codexResultRecord{Type: "turn.completed", StopReason: "end_turn"}}, nil
}

func (c *codexResult) discard() {
	if err := os.RemoveAll(c.dir); err != nil {
		logger.Runner.Warn("host backend: remove the codex folder", "error", err)
	}
}

type codexResultRecord struct {
	Type         string     `json:"type"`
	Result       string     `json:"result"`
	SessionID    string     `json:"session_id"`
	StopReason   string     `json:"stop_reason"`
	IsError      bool       `json:"is_error"`
	TotalCostUSD float64    `json:"total_cost_usd"`
	Usage        codexUsage `json:"usage"`
	Subtype      string     `json:"subtype,omitempty"`
}

type codexUsage struct {
	InputTokens              int `json:"input_tokens"`
	OutputTokens             int `json:"output_tokens"`
	CacheReadInputTokens     int `json:"cache_read_input_tokens"`
	CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
}

// codexEvent captures the union of fields we sniff from codex's JSON events.
// Unknown fields are ignored by json.Unmarshal, so this is forward-compatible.
type codexEvent struct {
	Type       string   `json:"type"`
	SessionID  string   `json:"session_id,omitempty"`
	StopReason string   `json:"stop_reason,omitempty"`
	Message    string   `json:"message,omitempty"` // of an "error" event
	Error      struct { // of a "turn.failed" event
		Message string `json:"message"`
	} `json:"error,omitzero"`
	TotalCostUSD *float64 `json:"total_cost_usd,omitzero"`
	Usage        *struct {
		InputTokens              int `json:"input_tokens"`
		OutputTokens             int `json:"output_tokens"`
		CacheReadInputTokens     int `json:"cache_read_input_tokens"`
		CachedInputTokens        int `json:"cached_input_tokens"`
		CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
	} `json:"usage,omitzero"`
}

func (c *codexResult) line(line []byte) {
	c.lines = true
	var evt codexEvent
	if json.Unmarshal(line, &evt, jsonopt.Read) != nil {
		return // a line that is no event is only passed on
	}
	if evt.SessionID != "" {
		c.record.SessionID = evt.SessionID
	}
	if evt.StopReason != "" {
		c.record.StopReason = evt.StopReason
	}
	if evt.TotalCostUSD != nil {
		c.record.TotalCostUSD = *evt.TotalCostUSD
	}
	switch evt.Type {
	case "turn.failed":
		c.failed = true
		c.failure = evt.Error.Message
	case "error":
		// Codex also reports what it gets over, such as a lost connection; a
		// turn that is completed afterwards did not fail.
		c.failed = true
		c.failure = evt.Message
	case "turn.completed":
		c.failed = false
		if u := evt.Usage; u != nil {
			c.record.Usage = codexUsage{
				InputTokens:              u.InputTokens,
				OutputTokens:             u.OutputTokens,
				CacheReadInputTokens:     u.CacheReadInputTokens,
				CacheCreationInputTokens: u.CacheCreationInputTokens,
			}
			if u.CacheReadInputTokens == 0 {
				c.record.Usage.CacheReadInputTokens = u.CachedInputTokens // codex's own name for it
			}
		}
	}
}

func (c *codexResult) result() any {
	message, err := os.ReadFile(c.lastMessageFile())
	if err != nil && !os.IsNotExist(err) {
		logger.Runner.Warn("host backend: read the final message of codex", "error", err)
	}
	c.record.Result = strings.TrimSpace(string(message))
	if c.failed && c.failure != "" {
		c.record.Result = c.failure
	}
	if c.failed || !c.lines && c.record.Result == "" {
		c.record.IsError = true
		c.record.StopReason = "error_during_execution"
		c.record.Subtype = "error_during_execution"
	}
	return c.record
}
