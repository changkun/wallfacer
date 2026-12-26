// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"cmp"
	"encoding/json/jsontext"
	"io"
)

// ID identifies a harness implementation. String values match the
// existing sandbox.Type values for forward compatibility.
//
//ts:export HarnessID
type ID string

// Tier-A harness identifiers.
const (
	Claude   ID = "claude"
	Codex    ID = "codex"
	Cursor   ID = "cursor"
	OpenCode ID = "opencode"
	Pi       ID = "pi"

	// Topos is the native, in-process latere.ai harness. Unlike the Tier-A
	// CLI harnesses it does not shell out to a subprocess; the runner drives
	// it in-process through internal/agentgraph (a single-agent run is a
	// one-node topos region). Launch therefore returns an error — see
	// topos.go — and callers must route Topos through the in-process seam.
	Topos ID = "topos"
)

// Harness adapts a coding-agent CLI to wallfacer's canonical task model.
type Harness interface {
	// ID returns the harness identifier.
	ID() ID

	// Program is what has to be on the computer.
	Program() Program

	// Can is what somebody who gives it work can count on.
	Can() Abilities

	// Launch returns how the program is started for a request.
	Launch(req Request) (Command, error)

	// ParseEvent parses one NDJSON line of harness output into a
	// canonical Event. Lines the harness does not recognize should be
	// returned as Event{Kind: KindUnknown} rather than an error, so that
	// a new kind of line does not end a run.
	ParseEvent(raw []byte) (Event, error)
}

// Program is the command-line program of a harness.
type Program struct {
	Name    string // as its maker calls it
	Command string // looked for in PATH; empty when the harness is a part of this server
	Setting string // the variable that names another place for it
	Install string // the command that installs it, or else
	Page    string // the page that says how it is installed
}

// Abilities are what a harness can do beyond answering a prompt.
type Abilities struct {
	// Resume is to go on with a session. Without it Request.SessionID is ignored.
	Resume bool
	// Fork is to go on in a copy of a session. Without it Request.Fork is ignored.
	Fork bool
	// Toolless is to have no tool at all with [PermissionNone]. A harness without it can
	// still read the files of the computer.
	Toolless bool
	// Works is to work on a task in the way that a person counts on: it waits for them before
	// the work lands, and it reports what it has used. A harness without it only answers,
	// unless somebody names it.
	Works bool
}

// Command is how the program of a harness is started.
type Command struct {
	Args  []string
	Input io.Reader // what it reads from its input; nil for nothing
	// Report gathers the result of a program that prints none. It is nil for the others.
	Report Report
}

// Report gathers the result of a run from the output of its program.
type Report interface {
	// Line looks at one line of the output.
	Line(line []byte)
	// Result returns the record of the run after the last line, in a form that the
	// harness parses.
	Result() any
	// Discard removes what the report keeps on disk.
	Discard()
}

// Request is the canonical task input handed to a harness or executor.
// Fields not supported by a given harness are silently ignored — the
// harness is responsible for choosing a reasonable degradation.
type Request struct {
	Prompt     string     // empty to go on with a session that was cut off
	Cwd        string     // the folder to work in; empty for that of this server
	Writable   []string   // folders beside Cwd that a sandbox must let the agent write into
	Model      string     // harness-specific format (e.g. "sonnet" vs "openai/gpt-5")
	SessionID  string     // empty ⇒ new session; non-empty ⇒ resume
	Fork       bool       // go on in a copy of the session, which stays as it is; see [Abilities]
	Permission Permission // None | ReadOnly | Edit | Full
}

// orGoOn returns the prompt, or for an empty one what makes a program go on that takes none.
func (r Request) orGoOn() string { return cmp.Or(r.Prompt, "Continue.") }

// Event is one canonical update from a harness's output stream.
type Event struct {
	Kind       EventKind
	SessionID  string
	Text       string    // populated for KindAssistantText / KindResult
	Subtype    string    // harness-specific result subtype (e.g. error_max_tokens)
	Tool       *ToolCall // populated for KindToolCall{Start,End}
	Usage      *Usage    // populated on KindResult
	StopReason string    // populated on KindResult
	Model      string    // model the harness reports for this event: init lines carry the session primary, assistant lines the per-turn model; empty when the harness does not report one
}

// EventKind enumerates canonical event types.
type EventKind int

// EventKind values. Implementations that encounter an unrecognised
// event MUST emit KindUnknown rather than an error.
const (
	KindUnknown EventKind = iota
	KindSystemInit
	KindAssistantText
	KindToolCallStart
	KindToolCallEnd
	KindUserResult
	KindResult
	KindError
	// KindThinking carries a reasoning / thinking block emitted on its own
	// output line (e.g. opencode "reasoning", codex reasoning items). Its
	// content rides in Event.Text, but consumers that accumulate the final
	// answer MUST ignore it (it is not the conclusion) — see the runner's
	// parseHarnessOutput, which keys the last-text fallback on
	// KindAssistantText only.
	KindThinking
)

// String returns the stable wire token for an EventKind, used by the
// normalized transcript stream (?format=normalized). Distinct from the int
// iota value so the wire shape never depends on enum ordering.
func (k EventKind) String() string {
	switch k {
	case KindSystemInit:
		return "system_init"
	case KindAssistantText:
		return "assistant"
	case KindThinking:
		return "thinking"
	case KindToolCallStart:
		return "tool_start"
	case KindToolCallEnd:
		return "tool_end"
	case KindUserResult:
		return "user_result"
	case KindResult:
		return "result"
	case KindError:
		return "error"
	default:
		return "unknown"
	}
}

// ToolCall carries the payload of KindToolCall{Start,End} events.
type ToolCall struct {
	ID     string
	Name   string
	Input  jsontext.Value
	Output jsontext.Value // populated on KindToolCallEnd
	Error  string         // populated when the tool call failed
}

// Usage carries token and cost accounting from a terminal Result event.
type Usage struct {
	InputTokens         int
	OutputTokens        int
	CacheCreationTokens int
	CacheReadTokens     int
	CostUSD             float64
}
