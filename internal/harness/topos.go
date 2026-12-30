// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"strings"

	"latere.ai/x/wallfacer/internal/account"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

func init() { Register(&toposHarness{}) }

// toposHarness is the agent that is a part of Wallfacer: the program is started again, with
// [BuiltInCommand] as its argument. It needs no program of anybody else and works with a key
// alone.
type toposHarness struct{}

// BuiltInCommand is the command of wallfacer that is the agent, see package builtin.
const BuiltInCommand = "agent"

// BuiltIn returns the harness that is a part of Wallfacer. Whoever starts agents has to say in
// [Binaries] where the program of Wallfacer is.
func BuiltIn() ID { return Topos }

// ID implements [Harness].
func (toposHarness) ID() ID { return Topos }

// Program implements [Harness].
func (toposHarness) Program() Program { return Program{Name: "Topos"} }

// Can implements [Harness].
func (toposHarness) Can() Abilities { return Abilities{Resume: true, Toolless: true, Works: true} }

// Launch implements [Harness]. The program reads the request from its input.
func (toposHarness) Launch(req Request) (Command, error) {
	if req.Sessions == "" {
		return Command{}, fmt.Errorf("%s: no folder for its conversations", Topos)
	}
	asked, err := json.Marshal(req, jsonopt.Write)
	if err != nil {
		return Command{}, err
	}
	return Command{Args: []string{BuiltInCommand}, Input: bytes.NewReader(asked)}, nil
}

// toposModel puts the word of its account before a model. A task or the file of an agent that
// names Topos can have one without it.
func toposModel(name string) string {
	word, _, both := strings.Cut(name, "/")
	if doors[word] != (Door{}) {
		return name
	}
	a, model, _ := AccountOf(name)
	switch {
	case a == account.Claude:
		return "anthropic/" + claudeVersion(model)
	case a == account.OpenAI:
		return "openai/" + model
	case both:
		return string(account.Latere) + "/" + name
	}
	return name // which the first account with a key is asked for
}

// What the program says in Subtype.
const (
	// Shortened is that the conversation so far was replaced by a summary.
	Shortened = "shortened"
	// AccountLimit, SessionLost and NoKey are why a run has failed, see [Reason].
	AccountLimit = "account_limit"
	SessionLost  = "session_lost"
	NoKey        = "no_key"
)

// Events implements [Harness]. A line is an [Event] already. The outputs of versions before
// v0.9.0, which are read once when they are converted, have lines of another form.
func (toposHarness) Events(line []byte) []Event {
	var before struct {
		Name    string         `json:"name"`
		Payload jsontext.Value `json:"payload"`
	}
	if json.Unmarshal(line, &before, jsonopt.Read) != nil {
		return nil
	}
	if before.Name != "" {
		return toposBefore(before.Name, before.Payload)
	}
	var e Event
	if json.Unmarshal(line, &e, jsonopt.Read) != nil || (e.Kind == KindUnknown && e.Usage == nil && e.Subtype == "") {
		return nil
	}
	e.shortened = e.Subtype == Shortened
	if e.Kind == KindError {
		e.because = new(map[string]Reason{AccountLimit: ReasonLimit, SessionLost: ReasonSessionLost, NoKey: ReasonNoKey}[e.Subtype])
	}
	return []Event{e}
}

// toposBefore reads a line of a version before v0.9.0.
func toposBefore(name string, payload jsontext.Value) []Event {
	var p struct {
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
		Request struct {
			InputTokens      int
			OutputTokens     int
			CacheReadTokens  int
			CacheWriteTokens int
			CostUSDMicro     int64
		} `json:"turn_usage"`
	}
	if json.Unmarshal(payload, &p, jsonopt.Read) != nil {
		return nil
	}
	tool := &ToolCall{ID: p.Tool.ID, Name: p.Tool.Name, Input: p.Tool.Input}
	switch name {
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

// Door is where the models of an account are asked. The names are those of variables, which
// come from the settings.
type Door struct {
	Key     string
	Address string
	Usual   string // the address without one in the settings
	Family  string // in which form its models are asked; empty where it depends on the model
	Many    bool   // it has the models of several makers and lists those that a key may use
}

// doors are the accounts whose models Topos runs, by the word that stands before the model.
var doors = map[string]Door{
	"anthropic":            {Key: "ANTHROPIC_API_KEY", Address: "ANTHROPIC_BASE_URL", Usual: "https://api.anthropic.com", Family: "anthropic"},
	"openai":               {Key: "OPENAI_API_KEY", Address: "OPENAI_BASE_URL", Usual: "https://api.openai.com", Family: "openai"},
	string(account.Latere): {Key: "LATERE_API_KEY", Address: "LATERE_BASE_URL", Usual: "https://api.latere.ai/v1/models", Many: true},
}

// DoorOf returns the door of a model by the word before its name.
func DoorOf(word string) (Door, bool) {
	d, ok := doors[word]
	return d, ok
}

// FirstDoor returns the word for the first account of which a key is there, and "" without any.
func FirstDoor(has func(key string) bool) string {
	for _, word := range []string{"anthropic", "openai", string(account.Latere)} {
		if has(doors[word].Key) {
			return word
		}
	}
	return ""
}

// DefaultOf returns the model of a door for which nobody has chosen one.
func DefaultOf(d Door) string {
	if d.Family == "openai" {
		return openAIDefault
	}
	return claudeVersion("")
}

// BuiltInKeys returns the variables with the keys that Topos takes.
func BuiltInKeys() []string {
	keys := make([]string, 0, len(doors))
	for _, d := range doors {
		keys = append(keys, d.Key)
	}
	return keys
}
