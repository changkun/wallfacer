// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"encoding/json/v2"
	"fmt"
	"strings"

	"latere.ai/x/pkg/ndjson"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// parseOutput tries to parse raw as a single JSON object first; if that fails
// it scans backwards through NDJSON lines looking for the result message.
//
// In stream-json format the final "result" message carries a non-empty
// stop_reason ("end_turn", "max_tokens", etc.). Verbose or debug lines may
// appear after the result message, so we prefer the last line that has
// stop_reason set and fall back to the last valid JSON if none does.
func parseOutput(raw string) (*agentOutput, error) {
	var output agentOutput
	if err := json.Unmarshal([]byte(raw), &output, jsonopt.Read); err == nil {
		normalizeConversationID(&output, raw)
		return &output, nil
	}
	// Scan NDJSON backwards for the terminal result line (non-empty
	// stop_reason), falling back to the last valid JSON object. Every line is a
	// candidate here — unlike the agent session, runner output carries no type gate.
	out, ok := ndjson.PreferResultLine(raw, true, nil,
		func(o *agentOutput) bool { return o.StopReason != "" })
	if !ok {
		return nil, fmt.Errorf("no valid JSON object found in output")
	}
	normalizeConversationID(&out, raw)
	return &out, nil
}

// normalizeConversationID ensures output.SessionID is populated. It prefers the
// parsed SessionID, falls back to ThreadID (Codex format), and finally scans
// the raw NDJSON for a session_id in early stream messages.
func normalizeConversationID(output *agentOutput, raw string) {
	if output == nil {
		return
	}
	if output.SessionID != "" {
		return
	}
	if output.ThreadID != "" {
		output.SessionID = output.ThreadID
		return
	}
	output.SessionID = extractSessionID([]byte(raw))
}

// extractSessionID scans raw NDJSON output for a session_id field.
// The agent emits session_id in early stream messages, so it is often
// present even when the container is killed mid-execution (e.g. timeout).
func extractSessionID(raw []byte) string {
	for line := range strings.SplitSeq(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var obj struct {
			SessionID string `json:"session_id"`
			ThreadID  string `json:"thread_id"`
		}
		if json.Unmarshal([]byte(line), &obj, jsonopt.Read) == nil {
			if obj.SessionID != "" {
				return obj.SessionID
			}
			if obj.ThreadID != "" {
				return obj.ThreadID
			}
		}
	}
	return ""
}
