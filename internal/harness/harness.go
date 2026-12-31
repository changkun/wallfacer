// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"cmp"
	"io"
)

// ID identifies a harness implementation. String values match the
// existing sandbox.Type values for forward compatibility.
//
//ts:export HarnessID
type ID string

// Tier-A harness identifiers.
const (
	Unset    ID = "" // the one that the model has
	Claude   ID = "claude"
	Codex    ID = "codex"
	Grok     ID = "grok"
	OpenCode ID = "opencode"
	Pi       ID = "pi"

	// Topos is the agent that is a part of Wallfacer, see [BuiltIn].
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

	// Events reads one line of JSON that the program printed. A line that is not known has
	// none, so that a new kind of line does not end a run.
	Events(line []byte) []Event
}

// Program is the command-line program of a harness.
type Program struct {
	Name    string // as its maker calls it
	Command string // looked for in PATH; empty when the harness is a part of Wallfacer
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
}

// Command is how the program of a harness is started.
type Command struct {
	Args  []string
	Input io.Reader // what it reads from its input; nil for nothing
	// File is the prompt for a program that takes a long one only from a file. Whoever starts
	// the program writes one, adds its path to Args, and removes it when the program has ended.
	File string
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
	Room       string     // the folder that was made for this work, with Cwd in it; empty when there is none
	Model      string     // harness-specific format (e.g. "sonnet" vs "openai/gpt-5")
	Address    string     // of the API, for a program that reads it from no variable; empty for that of its provider
	SessionID  string     // empty ⇒ new session; non-empty ⇒ resume
	Sessions   string     // the folder of the sessions, for a program that has none of its own
	Temporary  string     // the folder for what is needed until the program has ended; empty for that of the system
	Fork       bool       // go on in a copy of the session, which stays as it is; see [Abilities]
	Permission Permission // None | ReadOnly | Edit | Full
	// NoHelpers keeps the agent from starting agents of the program's own, which work in the same
	// folder and whose work nobody sees. A program that cannot be told so ignores it.
	NoHelpers bool
}

// orGoOn returns the prompt, or for an empty one what makes a program go on that takes none.
func (r Request) orGoOn() string { return cmp.Or(r.Prompt, "Continue.") }
