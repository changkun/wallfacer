// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notes

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/ask"
	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/pkg/headline"
)

// A Note is what its folder has, apart from the transcript.
//
//ts:export
type Note struct {
	ID      string `json:"id"`             // the name of its folder
	Title   string `json:"title"`          // empty when it has none
	Name    string `json:"name"`           // what to call it: the title, or what stands for it
	Empty   bool   `json:"empty,omitzero"` // nobody has put anything into it yet
	Text    string `json:"text"`           // Markdown, without the title
	Version string `json:"version"`        // of the title and the text, see [Folder.Save]
	// Transcript is whether there is one, see [Folder.Lines].
	Transcript bool `json:"transcript"`
	// Broken is a note.json that cannot be read. What it has is missing here.
	Broken bool `json:"broken,omitzero"`
	// Sent is whether everybody on the board that it is shared on has what it says now.
	Sent bool `json:"sent,omitzero"`
	Record
}

// A Record is what note.json has.
type Record struct {
	At time.Time `json:"at"` // when it was said, or written down
	// Project is the one that the note belongs to, and empty for the first one of the workspace.
	Project   string          `json:"project,omitempty"`
	People    []string        `json:"people"`
	Event     *calendar.Event `json:"event,omitzero"` // the one it comes from, as it was then
	Brief     Brief           `json:"brief,omitzero"`
	WriteUp   WriteUp         `json:"write_up"`
	Sound     Sound           `json:"sound,omitzero"`
	Proposals []Proposal      `json:"proposals"`
	Shared    *Sharing        `json:"shared,omitzero"` // nil for one that is on no board
}

func (n Note) empty() bool {
	return n.Title == "" && n.Text == "" && !n.Transcript && !n.Broken && n.Event == nil && n.Shared == nil &&
		n.Sound.State == NoSound && n.Brief.State == NotWritten && len(n.Proposals) == 0
}

// name returns how to call a note. One without a title is known by how its text begins,
// and one without a text by when it was.
func (n Note) name() string {
	if name := cmp.Or(n.Title, headline.Plain(headline.Sentence(n.Text))); name != "" {
		return name
	}
	what := "Note"
	if n.Transcript || n.Sound.State != NoSound {
		what = "Recording"
	}
	return what + " of " + n.At.Local().Format("Jan 2, 15:04")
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
	Problem ask.Problem `json:"problem,omitempty"`
	Since   time.Time   `json:"since,omitzero"` // when it began, or ended
	// Before and After are the versions of the note when the agent was done, without
	// and with what it wrote.
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

// become goes on to another state. The versions stay: what the agent wrote is still in the note.
func (w *WriteUp) become(state WriteUpState, why ask.Problem) {
	w.State, w.Problem, w.Since = state, why, time.Now()
}

// wantsMore lets a note that is written up be written up once more, because there is
// something in it that the agent did not know.
func (w *WriteUp) wantsMore() {
	if w.State == Written {
		w.State = NotWritten
	}
}

// followsSound has the write-up begin once the sound that waits is in the transcript, also
// where the note was written up before: what is recorded is written up without being asked.
func (w *WriteUp) followsSound() {
	if w.State != Writing {
		w.become(Planned, "")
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
