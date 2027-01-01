// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"bytes"
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"
	"iter"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// Event is one thing that an agent did, in a form that is the same for every program. As a
// line of JSON it is stored, sent to the console, and read again by [ReadEvents].
//
//ts:export AgentEvent
type Event struct {
	Kind       EventKind `json:"kind"`
	Text       string    `json:"text,omitempty"`    // what the agent says or thinks, the result, or what went wrong
	Tool       *ToolCall `json:"tool,omitzero"`     // of a tool that starts or ends
	Usage      *Usage    `json:"usage,omitzero"`    // of a run that ends, of it so far for [KindUsed], and of one request to a model on a line that is [KindUnknown]
	Subtype    string    `json:"subtype,omitempty"` // the program's own name for how a run ended
	StopReason string    `json:"stop_reason,omitempty"`
	SessionID  string    `json:"session_id,omitempty"`
	// Model is the one that the run was started with, or that wrote the text. Not every program
	// names it.
	Model string `json:"model,omitempty"`
	// Helper is set on what another agent did that the program has started itself: it names the
	// use of the tool that started it. What a helper says is not what the agent says.
	Helper string `json:"helper,omitempty"`
	// Code and Detail belong to an error that this server reports and not the program: a name
	// that does not change, and the cause in the words of the system.
	Code   string `json:"code,omitempty"`
	Detail string `json:"detail,omitempty"`
	// Turn is the number of the turn that the next events are of, for [KindTurn]. Without one, what
	// follows is of agents that work now.
	Turn int `json:"turn,omitzero"`
	// Tokens is an estimate of what the agent has thought so far, for [KindThinking]. An event
	// that has it comes while the agent still thinks, and the next one replaces it.
	Tokens int `json:"tokens,omitzero"`
	// At is when the program told of it, in milliseconds since 1970. What was read from an
	// output of earlier has no time.
	At int64 `json:"at,omitzero"`

	// request is the program's own name for the request that Usage is of. More than one line
	// can tell of it.
	request string
	// shortened says that the program has replaced the conversation so far by a summary.
	shortened bool
	// sinceLast says that Usage is of what came after the last result of the same run.
	sinceLast bool
	// because is why the run failed, of a program that says it. Of the others it is guessed.
	because *Reason
}

// EventKind says what an event is.
//
//ts:export AgentEventKind
type EventKind string

// The kinds of events. A line that has none of them is [KindUnknown].
const (
	KindSystemInit    EventKind = "system_init" // a run begins; every run has it first
	KindAssistantText EventKind = "assistant"   // the agent says something, a whole paragraph at least
	KindThinking      EventKind = "thinking"    // which is never the answer
	KindToolCallStart EventKind = "tool_start"
	KindToolCallEnd   EventKind = "tool_end" // some programs report only this one
	KindResult        EventKind = "result"   // the run is over
	KindError         EventKind = "error"    // the run failed, unless a result follows
	KindUsed          EventKind = "used"     // what the run has used so far, of programs that tell of each request
	KindTurn          EventKind = "turn"     // written by this server before what a turn of a task did
)

// KindUnknown is a line that says nothing about the work. It may still name the session or the
// model, or what a request has used. It is not passed on, only the sum of the requests as
// [KindUsed].
const KindUnknown EventKind = ""

// ToolCall is the use of a tool.
//
//ts:export AgentToolCall
type ToolCall struct {
	ID    string         `json:"id,omitempty"` // connects the start with the end
	Name  string         `json:"name,omitempty"`
	Input jsontext.Value `json:"input,omitzero"`
	Error string         `json:"error,omitempty"` // of a use that failed
	// Output is what the tool answered, without the middle of a long text. It comes with the
	// end, and not every program tells of it.
	Output string `json:"output,omitempty"`
}

// longestOutput is how much of the answer of a tool an event has, in bytes. The raw output of
// the program has all of it.
const longestOutput = 4000

// Shorten returns the answer of a tool for its event. What a command prints first and last
// says the most, so a long one lacks its middle.
func Shorten(text string) string {
	text = strings.TrimRight(text, " \t\r\n")
	if len(text) <= longestOutput {
		return text
	}
	head, tail := text[:longestOutput/2], text[len(text)-longestOutput/2:]
	if at := strings.LastIndexByte(head, '\n'); at > 0 {
		head = head[:at]
	}
	if at := strings.IndexByte(tail, '\n'); at >= 0 {
		tail = tail[at+1:]
	}
	return strings.ToValidUTF8(head, "") + "\n…\n" + strings.ToValidUTF8(tail, "")
}

// OnKind says what kind of thing a tool is used on.
type OnKind int

// The kinds of things.
const (
	OnNothing OnKind = iota // or something that is not known
	OnCommand
	OnFile  // or a folder
	OnWords // that are searched for
	OnAddress
	OnPrompt // for another agent
)

// usedOn has the names that the programs give to what a tool is used on. The first one that a tool
// was given counts, so whoever looks for something in a folder is about the words.
var usedOn = []struct {
	name string
	kind OnKind
}{
	{"command", OnCommand},
	{"cmd", OnCommand},
	{"file_path", OnFile},
	{"filePath", OnFile},
	{"pattern", OnWords},
	{"query", OnWords},
	{"url", OnAddress},
	{"path", OnFile},
	{"prompt", OnPrompt},
}

// UsedOn returns what the tool is used on, and of which kind that is.
func (t ToolCall) UsedOn() (OnKind, string) {
	var input map[string]any
	if json.Unmarshal(t.Input, &input, jsonopt.Read) != nil {
		return OnNothing, ""
	}
	for _, one := range usedOn {
		if on, ok := input[one.name].(string); ok && on != "" {
			return one.kind, on
		}
	}
	return OnNothing, ""
}

// On returns what the tool is used on: the command, the file, or what is searched for. It is
// empty for a tool that is not known to have such a thing.
func (t ToolCall) On() string {
	_, on := t.UsedOn()
	return on
}

// StartsAgent reports whether another agent works while the tool is in use, see Helper of [Event].
func (t ToolCall) StartsAgent() bool { return t.Name == "Task" || t.Name == "Agent" }

// Usage is what a run has used. InputTokens leaves out what came from the cache.
//
//ts:export AgentUsage
type Usage struct {
	InputTokens         int     `json:"input_tokens,omitzero"`
	OutputTokens        int     `json:"output_tokens,omitzero"`
	ThinkingTokens      int     `json:"thinking_tokens,omitzero"` // the part of OutputTokens that is thought and not said, when the program tells it
	CacheReadTokens     int     `json:"cache_read_tokens,omitzero"`
	CacheCreationTokens int     `json:"cache_creation_tokens,omitzero"`
	CostUSD             float64 `json:"cost_usd,omitzero"`
}

// Plus adds what was used elsewhere.
func (u Usage) Plus(v Usage) Usage {
	return Usage{
		InputTokens: u.InputTokens + v.InputTokens, OutputTokens: u.OutputTokens + v.OutputTokens, ThinkingTokens: u.ThinkingTokens + v.ThinkingTokens,
		CacheReadTokens: u.CacheReadTokens + v.CacheReadTokens, CacheCreationTokens: u.CacheCreationTokens + v.CacheCreationTokens,
		CostUSD: u.CostUSD + v.CostUSD,
	}
}

// Output is what is known of a run from its events.
type Output struct {
	// Answer is the result, or the last words of an agent whose program gives none. For a run
	// that failed it says why, and for one that did not come to its end it is empty.
	Answer     string
	Said       []string // every text of the agent
	SessionID  string
	StopReason string
	Model      string // the one that the run was started with, when the program names it
	Usage      Usage  // of a run that has ended
	SoFar      Usage  // what the program has told of while it worked; not every one does
	Ended      bool   // the program said that the run is over
	Failed     bool   // and that it failed
	Read       bool   // there was an event at all
	worked     bool   // the agent did something
	closing    int    // how many of the last texts in Said came after all that it did
	// Shortened means that the program has replaced the conversation by a summary on the way,
	// so that the session can have lost what it was told. Not every program says so.
	Shortened bool

	because  *Reason
	raw      string          // the error as the program has printed it, where Answer is not that
	requests map[string]bool // those that are in SoFar
}

// add takes an event into account. The last one that ends a run counts.
func (o *Output) add(e Event) {
	o.SessionID = cmp.Or(e.SessionID, o.SessionID)
	// The first line names the model of the run, the later ones those of its helpers.
	o.Model = cmp.Or(o.Model, e.Model)
	o.Shortened = o.Shortened || e.shortened
	switch e.Kind {
	case KindUnknown:
		o.count(e)
		return
	case KindAssistantText:
		if e.Text != "" && e.Helper == "" {
			o.Said, o.worked = append(o.Said, e.Text), true
			o.closing++
		}
	case KindThinking, KindToolCallStart, KindToolCallEnd:
		o.worked, o.closing = true, 0
	case KindResult, KindError:
		o.Ended, o.Failed = true, e.Kind == KindError
		o.Answer, o.StopReason, o.because, o.raw = e.Text, e.StopReason, e.because, ""
		if said := withoutJSON(e.Text); o.Failed && said != e.Text {
			o.Answer, o.raw = said, e.Text
		}
		if o.Answer == "" && len(o.Said) > 0 {
			o.Answer = o.Said[len(o.Said)-1]
		}
		if !e.sinceLast {
			o.Usage = Usage{}
		}
		if e.Usage != nil {
			o.Usage = o.Usage.Plus(*e.Usage)
		}
	case KindSystemInit:
	}
	o.Read = true
}

// count adds what one request has used, once.
func (o *Output) count(e Event) {
	if e.Usage == nil || o.requests[e.request] {
		return
	}
	if e.request != "" {
		if o.requests == nil {
			o.requests = map[string]bool{}
		}
		o.requests[e.request] = true
	}
	o.SoFar = o.SoFar.Plus(*e.Usage)
}

// Words returns what the agent said after its last step, in all of its texts, which is what the
// console shows as its answer. When there is nothing, or the result says something else, it is
// the result, and all that the agent said in a run without one.
func (o *Output) Words() string {
	last := strings.Join(o.Said[len(o.Said)-o.closing:], "\n\n")
	if last != "" && strings.Contains(last, strings.TrimSpace(o.Answer)) {
		return last
	}
	return cmp.Or(o.Answer, strings.Join(o.Said, "\n\n"))
}

// Listener reads what a program prints while it prints it. Lines that are no event of the
// program, such as warnings, are left out.
type Listener struct {
	Output

	// Heard gets each event that is written, when it is set.
	Heard func(Event)

	program Harness
	to      io.Writer
	rest    []byte
	live    bool // the program prints now
}

// Listen returns a listener to a program that writes each event as a line of JSON to to, one
// line at a time. What to answers is not looked at: a run does not depend on its audience.
func Listen(program ID, to io.Writer) *Listener {
	h, _ := Lookup(program.OrDefault()) // without one there is no event
	return &Listener{program: h, to: to}
}

// BeginTurn writes the line that says of which turn the next events are, see [Event].
func BeginTurn(to io.Writer, turn int) error {
	line, err := json.Marshal(Event{Kind: KindTurn, Turn: turn}, jsonopt.Answer)
	if err != nil {
		return err
	}
	_, err = to.Write(append(line, '\n'))
	return err
}

// Follow is [Listen] for a program that runs now: its events have the time at which they came.
func Follow(program ID, to io.Writer) *Listener {
	l := Listen(program, to)
	l.live = true
	return l
}

// Write takes the next piece of the output, which may end inside a line.
func (l *Listener) Write(p []byte) (int, error) {
	l.rest = append(l.rest, p...)
	for {
		line, rest, whole := bytes.Cut(l.rest, []byte("\n"))
		if !whole {
			return len(p), nil
		}
		l.line(line)
		l.rest = rest
	}
}

// End takes a last line without an end.
func (l *Listener) End() {
	l.line(l.rest)
	l.rest = nil
}

func (l *Listener) line(line []byte) {
	line = bytes.TrimSpace(line)
	if l.program == nil || len(line) == 0 || line[0] != '{' {
		return
	}
	for _, e := range l.program.Events(line) {
		l.Tell(e)
	}
}

// Tell adds an event that does not come from the program.
func (l *Listener) Tell(e Event) {
	if e.Kind != KindUnknown && e.Kind != KindSystemInit && !l.Read {
		l.Tell(Event{Kind: KindSystemInit}) // a program without such a line
	}
	if e.Tool != nil {
		e.Tool.Name = commonToolName(e.Tool.Name)
	}
	if l.live {
		e.At = time.Now().UnixMilli()
	}
	before, goesOn := l.SoFar, l.Read
	l.add(e)
	if e.Kind == KindSystemInit && goesOn {
		return // a program begins like this again when one of its helpers has ended
	}
	if e.sinceLast {
		e.Usage = new(l.Usage)
	}
	if e.Kind == KindUnknown {
		if !l.Read || l.SoFar == before {
			return
		}
		e = Event{Kind: KindUsed, Usage: new(l.SoFar), At: e.At}
	}
	if l.Heard != nil {
		l.Heard(e)
	}
	if line, err := json.Marshal(e, jsonopt.Write); err == nil { // it can only fail on the input of a tool, which was read from JSON
		_, _ = l.to.Write(append(line, '\n')) // see Listen
	}
}

// ReadEvents returns the events in lines that a Listener has written. A line that is none is
// passed over.
func ReadEvents(lines []byte) iter.Seq[Event] {
	return func(yield func(Event) bool) {
		for line := range bytes.Lines(lines) {
			var e Event
			if json.Unmarshal(line, &e, jsonopt.Read) == nil && e.Kind != KindUnknown && !yield(e) {
				return
			}
		}
	}
}

// commonToolName returns one name for the tools that the programs have in common.
func commonToolName(name string) string {
	name = strings.TrimSpace(name)
	switch strings.ToLower(name) {
	case "bash", "shell", "command_execution", "run_terminal_cmd":
		return "Bash"
	case "read", "read_file", "read_file_tool", "file_read", "readfile":
		return "Read"
	case "write", "write_file", "write_file_tool", "file_write", "writefile":
		return "Write"
	case "edit", "edit_file", "modify_file", "file_change", "patch", "search_replace":
		return "Edit"
	case "glob":
		return "Glob"
	case "grep", "search", "find":
		return "Grep"
	case "ls", "list", "list_dir":
		return "LS"
	case "websearch", "web_search":
		return "WebSearch"
	case "webfetch", "web_fetch":
		return "WebFetch"
	case "task":
		return "Task"
	}
	return name
}

// inputOf returns the input of a tool that takes one word.
func inputOf(name, value string) jsontext.Value {
	input, err := json.Marshal(map[string]string{name: value}, jsonopt.Write)
	if err != nil {
		return nil // which it never is for a text
	}
	return input
}

// messageIn returns the message of an error that a program gives as a text or as an object,
// and any other as it is.
func messageIn(raw jsontext.Value) string {
	var text string
	if raw.Kind() == 'n' || json.Unmarshal(raw, &text, jsonopt.Read) == nil {
		return messageOf(text)
	}
	var object struct {
		Message string         `json:"message"`
		Error   jsontext.Value `json:"error"`
	}
	switch err := json.Unmarshal(raw, &object, jsonopt.Read); {
	case err == nil && object.Message != "":
		return messageOf(object.Message)
	case err == nil && len(object.Error) > 0:
		return messageIn(object.Error)
	}
	return string(raw)
}

// messageOf returns the message in a text that is the answer of a provider, passed on as it
// came, and any other text as it is.
func messageOf(text string) string {
	if raw := jsontext.Value(text); strings.HasPrefix(text, "{") && raw.IsValid() {
		return messageIn(raw)
	}
	return text
}
