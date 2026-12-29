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
	"regexp"
	"slices"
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
	// Code and Detail belong to an error that this server reports and not the program: a name
	// that does not change, and the cause in the words of the system.
	Code   string `json:"code,omitempty"`
	Detail string `json:"detail,omitempty"`
	// Turn is the number of the turn that begins, for [KindTurn]. The one that is under way has
	// none.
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

// answered returns the answer of a tool for its event. What a command prints first and last
// says the most, so a long one lacks its middle.
func answered(text string) string {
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

// On returns what the tool is used on: the command, the file, or what is searched for. It is
// empty for a tool that is not known to have such a thing.
func (t ToolCall) On() string {
	return t.given().first("command", "cmd", "file_path", "filePath", "pattern", "query", "url", "path", "prompt")
}

// Command returns the command that the tool runs. It is empty for a tool that runs none.
func (t ToolCall) Command() string { return t.given().first("command", "cmd") }

// Wrote returns the files that the tool writes, as the agent has named them. Every program has
// other names for its tools, so that a tool writes follows from what it is given too: a text for a
// file, or a patch. What else a command writes is not known.
func (t ToolCall) Wrote() []string {
	input := t.given()
	if file := input.first("file_path", "filePath", "path", "notebook_path"); file != "" {
		if slices.Contains(writers, t.Name) || slices.ContainsFunc(written, input.has) {
			return []string{file}
		}
		return nil
	}
	var files []string
	for _, value := range input {
		text, _ := value.(string)
		for _, file := range patched.FindAllStringSubmatch(text, -1) {
			files = append(files, file[1])
		}
	}
	return files
}

var (
	// writers are the tools that do nothing but write.
	writers = []string{"Write", "Edit", "delete"}
	// written is what a tool is given to put into a file.
	written = []string{"content", "file_text", "edits", "new_string", "newString", "newText", "new_str", "new_source"}
	// patched finds the files that a patch changes.
	patched = regexp.MustCompile(`(?m)^(?:\*\*\* (?:(?:Add|Update|Delete) File|Move to): |(?:---|\+\+\+) (?:[ab]/)?)(.+?)\s*$`)
)

// given is what a tool was given, by name. A text without a name has the empty one.
type given map[string]any

func (t ToolCall) given() given {
	var input any
	if json.Unmarshal(t.Input, &input, jsonopt.Read) != nil {
		return nil // it was given nothing
	}
	if named, ok := input.(map[string]any); ok {
		return named
	}
	return given{"": input}
}

// first returns the first of these that is a text.
func (g given) first(names ...string) string {
	for _, name := range names {
		if text, ok := g[name].(string); ok && text != "" {
			return text
		}
	}
	return ""
}

func (g given) has(name string) bool { _, ok := g[name]; return ok }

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

func (u Usage) plus(v Usage) Usage {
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
	// Shortened means that the program has replaced the conversation by a summary on the way,
	// so that the session can have lost what it was told. Not every program says so.
	Shortened bool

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
		if e.Text != "" {
			o.Said, o.worked = append(o.Said, e.Text), true
		}
	case KindThinking, KindToolCallStart, KindToolCallEnd:
		o.worked = true
	case KindResult, KindError:
		o.Ended, o.Failed = true, e.Kind == KindError
		o.Answer, o.StopReason, o.Usage = e.Text, e.StopReason, Usage{}
		if o.Answer == "" && len(o.Said) > 0 {
			o.Answer = o.Said[len(o.Said)-1]
		}
		if e.Usage != nil {
			o.Usage = *e.Usage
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
	o.SoFar = o.SoFar.plus(*e.Usage)
}

// Words returns the answer, or all that the agent said in a run without one.
func (o *Output) Words() string { return cmp.Or(o.Answer, strings.Join(o.Said, "\n\n")) }

// Listener reads what a program prints while it prints it. Lines that are no event of the
// program, such as warnings, are left out.
type Listener struct {
	Output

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
	before := l.SoFar
	l.add(e)
	if e.Kind == KindUnknown {
		if !l.Read || l.SoFar == before {
			return
		}
		e = Event{Kind: KindUsed, Usage: new(l.SoFar), At: e.At}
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
	case "bash", "shell", "command_execution":
		return "Bash"
	case "read", "read_file", "read_file_tool", "file_read", "readfile":
		return "Read"
	case "write", "write_file", "write_file_tool", "file_write", "writefile":
		return "Write"
	case "edit", "edit_file", "modify_file", "file_change", "patch":
		return "Edit"
	case "glob":
		return "Glob"
	case "grep", "search", "find":
		return "Grep"
	case "ls", "list":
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
