// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notes

import (
	"slices"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/calendar"
)

// A Note is what its folder has, apart from the transcript.
//
//ts:export
type Note struct {
	ID      string `json:"id"`      // the name of its folder
	Title   string `json:"title"`   // empty when it has none
	Text    string `json:"text"`    // Markdown, without the title
	Version string `json:"version"` // of the title and the text, see [Folder.Save]
	// Transcript is whether there is one, see [Folder.Lines].
	Transcript bool `json:"transcript"`
	// Broken is a note.json that cannot be read. What it has is missing here.
	Broken bool `json:"broken,omitzero"`
	Record
}

// A Record is what note.json has.
type Record struct {
	At        time.Time       `json:"at"` // when it was said, or written down
	People    []string        `json:"people"`
	Event     *calendar.Event `json:"event,omitzero"` // the one it comes from, as it was then
	Brief     Brief           `json:"brief,omitzero"`
	WriteUp   WriteUp         `json:"write_up"`
	Sound     Sound           `json:"sound,omitzero"`
	Proposals []Proposal      `json:"proposals"`
}

// complete gives the lists that are missing in a file that somebody wrote by hand.
func (r *Record) complete() {
	if r.People == nil {
		r.People = []string{}
	}
	if r.Proposals == nil {
		r.Proposals = []Proposal{}
	}
}

// A WriteUp is how far the agent is that writes a note up.
//
//ts:export NoteWriteUp
type WriteUp struct {
	State WriteUpState `json:"state"`
	// Problem is why it failed.
	Problem Problem   `json:"problem,omitempty"`
	Since   time.Time `json:"since,omitzero"` // when it began, or ended
	// Before and After are the versions of the note when the agent was done, without
	// and with what it wrote.
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

// wantsMore lets a note that is written up be written up once more, because there is
// something in it that the agent did not know.
func (w *WriteUp) wantsMore() {
	if w.State == Written {
		w.State = NotWritten
	}
}

// A WriteUpState says whether a note was written up.
//
//ts:export NoteWriteUpState
type WriteUpState string

// The states of a write-up.
const (
	NotWritten WriteUpState = ""
	Planned    WriteUpState = "planned" // begins once the sound is written down, see [Folder.Plan]
	Writing    WriteUpState = "writing"
	Written    WriteUpState = "done"
	Failed     WriteUpState = "failed"
)

// A Problem is why a write-up failed.
//
//ts:export NoteProblem
type Problem string

// The problems of a write-up.
const (
	Interrupted Problem = "interrupted" // the server stopped meanwhile
	AtLimit     Problem = "limit"       // of the account, or of what the agent can read
	NoAgent     Problem = "no_agent"    // its program is not installed
	NoAnswer    Problem = "no_answer"
	NoForm      Problem = "no_form"  // two answers that were not in the form
	TookLong    Problem = "too_long" // no answer in time
	NotSaved    Problem = "not_saved"
)

// A Proposal is something to do that was found in a note. It becomes a task or a spec
// only when a person says so.
//
//ts:export NoteProposal
type Proposal struct {
	ID     string `json:"id"` // unique in its note
	Kind   Kind   `json:"kind"`
	Title  string `json:"title"`
	Prompt string `json:"prompt"`
	For    string `json:"for,omitempty"` // who should do it
	// Source is the sentence that it is about, and Found whether it was said.
	Source string `json:"source"`
	Found  bool   `json:"found"`
	// Same is what had this purpose before.
	Same      *Link  `json:"same,omitzero"`
	Dismissed bool   `json:"dismissed,omitzero"`
	Task      string `json:"task,omitempty"` // the ID of the task that it became
	Spec      *Link  `json:"spec,omitzero"`  // the spec that was written for it
}

// Open reports whether nobody has decided about the proposal.
func (p Proposal) Open() bool { return !p.Dismissed && p.Task == "" && p.Spec == nil }

// WantsSpec reports whether a spec may be written for the proposal, which has none yet.
func (p Proposal) WantsSpec() bool { return p.Open() && (p.Same == nil || p.Same.Kind != KindSpec) }

// A Kind is what something to do should become.
//
//ts:export NoteProposalKind
type Kind string

// The kinds. One that is large or not clear yet needs a spec before a task.
const (
	KindTask Kind = "task"
	KindSpec Kind = "spec"
)

// A Link names a task or a spec of the workspace.
//
//ts:export NoteLink
type Link struct {
	Kind   Kind   `json:"kind"`
	ID     string `json:"id"`               // of the task, or the path of the spec
	Folder string `json:"folder,omitempty"` // of the spec
	// Title is empty for a task in a note: not everybody who may read the note may see
	// every task.
	Title string `json:"title,omitempty"`
}

// withPeople adds those who are not among the people yet.
func withPeople(people []string, more ...string) []string {
	people = slices.Clone(people)
	for _, name := range more {
		name = oneLine(name)
		if name != "" && !slices.ContainsFunc(people, func(p string) bool { return strings.EqualFold(p, name) }) {
			people = append(people, name)
		}
	}
	return people
}
