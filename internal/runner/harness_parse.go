// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"errors"
	"fmt"
	"strings"

	"latere.ai/x/wallfacer/internal/harness"
)

// agentUsage is what a run spent.
type agentUsage struct {
	InputTokens              int
	OutputTokens             int
	CacheReadInputTokens     int
	CacheCreationInputTokens int
}

// agentOutput is what the runner reads from the output of an agent.
type agentOutput struct {
	Result        string
	SessionID     string
	StopReason    string
	IsError       bool
	Ended         bool // the agent printed the event that ends a run
	TotalCostUSD  float64
	Usage         agentUsage
	ActualSandbox harness.ID // the harness that ran
	ObservedModel string     // the model that ran, when the harness names one
}

// parseHarnessOutput reads the output of a run on harness sb, one event per
// line. The last event that ends a run counts. When it has no text of its own,
// the answer is the last text the agent wrote; what it wrote while thinking is
// none. The session is read from any event, so a run that was cut off has it.
func parseHarnessOutput(sb harness.ID, raw string) (*agentOutput, error) {
	h, ok := harness.Lookup(sb)
	if !ok {
		return nil, fmt.Errorf("unknown harness %q", sb)
	}
	out := &agentOutput{ActualSandbox: sb}
	var lastText, session string
	known := false
	for line := range strings.SplitSeq(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] != '{' {
			continue
		}
		evt, err := h.ParseEvent([]byte(line))
		if err != nil {
			continue // noise between the events
		}
		if evt.SessionID != "" {
			session = evt.SessionID
		}
		if out.ObservedModel == "" {
			// The first line names the model of the session, the later ones
			// those of its helpers.
			out.ObservedModel = evt.Model
		}
		switch evt.Kind {
		case harness.KindUnknown:
			continue
		case harness.KindAssistantText:
			if evt.Text != "" {
				lastText = evt.Text
			}
		case harness.KindResult, harness.KindError:
			out.Ended = true
			out.IsError = evt.Kind == harness.KindError
			out.Result = evt.Text
			out.StopReason = evt.StopReason
			out.SessionID = evt.SessionID
			out.TotalCostUSD, out.Usage = 0, agentUsage{}
			if evt.Usage != nil {
				out.TotalCostUSD = evt.Usage.CostUSD
				out.Usage = agentUsage{
					InputTokens:              evt.Usage.InputTokens,
					OutputTokens:             evt.Usage.OutputTokens,
					CacheReadInputTokens:     evt.Usage.CacheReadTokens,
					CacheCreationInputTokens: evt.Usage.CacheCreationTokens,
				}
			}
		default:
		}
		known = true
	}
	if !known {
		return nil, errors.New("no event of the agent in its output")
	}
	if out.SessionID == "" {
		out.SessionID = session
	}
	if out.Ended && out.Result == "" {
		out.Result = lastText
	}
	return out, nil
}
