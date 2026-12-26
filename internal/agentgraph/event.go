// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentgraph

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"sync"
	"time"

	"latere.ai/x/topos"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// Event is something that happened in a run: an agent began, said something or used a tool.
// One event on a line of JSON is the output of the run, as [harness.Topos] reads it.
type Event struct {
	Name    string         `json:"name"`            // as the library calls it, or one of those below
	Node    string         `json:"node,omitempty"`  // the agent in the trace
	AgentID string         `json:"agent,omitempty"` // its name, where the library says it
	At      time.Time      `json:"at,omitzero"`
	Payload jsontext.Value `json:"payload,omitempty"` // depends on the name
}

const (
	// EventBegin is the first event of a run. Its payload names the model.
	EventBegin = "Begin"
	// EventResult is the last event of a run that came to its end. Its payload has the answer
	// and what all agents have used.
	EventResult = "Result"
)

// Usage is what agents have used.
type Usage struct {
	InputTokens      int   `json:"input_tokens"` // without those from the cache
	OutputTokens     int   `json:"output_tokens"`
	CacheReadTokens  int   `json:"cache_read_tokens"`
	CacheWriteTokens int   `json:"cache_write_tokens"`
	CostUSDMicro     int64 `json:"cost_usd_micro"` // millionths of a dollar; 0 also when it is not known
}

// watch passes on what the library tells about a run, and adds up what is used.
type watch struct {
	mu   sync.Mutex // agents can work side by side
	told func(Event)
	used Usage
}

func (w *watch) see(e topos.Event) {
	w.mu.Lock()
	defer w.mu.Unlock()
	switch e.Name {
	case "TextDelta":
		return // a piece of what the next AssistantMessage says
	case topos.EventUsage:
		var p struct {
			Turn struct {
				InputTokens, OutputTokens, CacheReadTokens, CacheWriteTokens int
				CostUSDMicro                                                 *int64
			} `json:"turn_usage"`
		}
		if json.Unmarshal(e.PayloadJSON, &p, jsonopt.Read) == nil {
			w.used.InputTokens += p.Turn.InputTokens
			w.used.OutputTokens += p.Turn.OutputTokens
			w.used.CacheReadTokens += p.Turn.CacheReadTokens
			w.used.CacheWriteTokens += p.Turn.CacheWriteTokens
			if cost := p.Turn.CostUSDMicro; cost != nil {
				w.used.CostUSDMicro += *cost
			}
		}
	}
	w.tell(Event{Name: e.Name, Node: e.SessionID, AgentID: e.AgentID, At: e.At, Payload: jsontext.Value(e.PayloadJSON)})
}

func (w *watch) tell(e Event) {
	if w.told != nil {
		w.told(e)
	}
}

// begin tells which model the agents run on.
func (w *watch) begin(model string) error {
	return w.say(EventBegin, struct {
		Model string `json:"model"`
	}{model})
}

// end tells the result.
func (w *watch) end(answer string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.say(EventResult, struct {
		Text  string `json:"text"`
		Usage Usage  `json:"usage"`
	}{answer, w.used})
}

func (w *watch) say(name string, payload any) error {
	data, err := json.Marshal(payload, jsonopt.Write)
	if err != nil {
		return fmt.Errorf("the event %s of a run: %w", name, err)
	}
	w.tell(Event{Name: name, At: time.Now().UTC(), Payload: data})
	return nil
}
