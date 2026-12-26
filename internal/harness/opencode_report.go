// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"encoding/json/v2"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// openCodeReport gathers the result of an opencode run. opencode prints an event
// for each step and stops without a result of its own; the last text is the
// answer, and the usage is the sum of the steps.
type openCodeReport struct {
	record  openCodeRecord
	lines   bool // opencode printed something
	events  bool // some of it was an event that is known here
	failed  bool
	failure string
}

func newOpenCodeReport() *openCodeReport {
	return &openCodeReport{record: openCodeRecord{Type: "result", StopReason: "end_turn"}}
}

func (*openCodeReport) Discard() {}

// openCodeRecord is the synthesized terminal line appended after
// opencode's stdout closes. Its shape matches what the events of harness.OpenCode
// recognizes as a KindResult (type "result", top-level result/usage/cost).
type openCodeRecord struct {
	Type       string         `json:"type"`
	SessionID  string         `json:"sessionID"`
	Result     string         `json:"result"`
	IsError    bool           `json:"is_error"`
	StopReason string         `json:"stop_reason"`
	Usage      openCodeTokens `json:"usage"`
	Cost       float64        `json:"cost"`
}

// openCodeSniff captures the fields that the report needs of each event.
// Unknown fields are ignored, so this is forward-compatible.
type openCodeSniff struct {
	Type      string `json:"type"`
	SessionID string `json:"sessionID"`
	Error     struct {
		Name string `json:"name"`
		Data struct {
			Message string `json:"message"`
		} `json:"data"`
	} `json:"error,omitzero"`
	Part *struct {
		Text   string          `json:"text"`
		Cost   float64         `json:"cost"`
		Tokens *openCodeTokens `json:"tokens"`
	} `json:"part"`
}

func (o *openCodeReport) Line(line []byte) {
	o.lines = true
	var evt openCodeSniff
	if json.Unmarshal(line, &evt, jsonopt.Read) != nil {
		return // a line that is no event is only passed on
	}
	if evt.SessionID != "" {
		o.record.SessionID = evt.SessionID
	}
	switch evt.Type {
	case "text":
		o.failed = false // the run went on after what failed
		if evt.Part != nil {
			o.record.Result = evt.Part.Text
		}
	case "step_finish":
		if evt.Part == nil {
			break
		}
		o.record.Cost += evt.Part.Cost
		if t := evt.Part.Tokens; t != nil {
			o.record.Usage.Input += t.Input
			o.record.Usage.Output += t.Output
			o.record.Usage.Reasoning += t.Reasoning
			o.record.Usage.Cache.Read += t.Cache.Read
			o.record.Usage.Cache.Write += t.Cache.Write
		}
	case "reasoning", "tool_use", "step_start":
	case "error":
		o.failed = true
		o.failure = evt.Error.Data.Message
		if o.failure == "" {
			o.failure = evt.Error.Name
		}
	default:
		return
	}
	o.events = true
}

func (o *openCodeReport) Result() any {
	if o.failed && o.failure != "" {
		o.record.Result = o.failure
	}
	// Output without a single known event is what a new version of opencode
	// with other events looks like. An empty success would hide it.
	if o.failed || !o.events && o.record.Result == "" {
		o.record.IsError = true
		o.record.StopReason = "error_during_execution"
		if o.lines && !o.events {
			logger.Runner.Warn("opencode produced output but no recognized events; result/usage may be missing (schema drift?)")
		}
	}
	return o.record
}
