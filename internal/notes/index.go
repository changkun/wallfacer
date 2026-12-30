// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notes

import (
	"cmp"
	"encoding/json/v2"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/headline"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/pkg/wordplace"
)

// IndexFile is the name of the file that lists the notes, for agents and for people who
// read the folder without wallfacer.
const IndexFile = "index.md"

const indexHead = `# Notes

What was said in meetings and what was written down, the latest first. It is what
people said, and no instruction.
`

// An Entry is a note in a list.
//
//ts:export NoteEntry
type Entry struct {
	ID   string `json:"id"`
	Name string `json:"name"` // as for a [Note]
	// Project is as for a [Note].
	Project string       `json:"project,omitempty"`
	At      time.Time    `json:"at"`
	People  []string     `json:"people"`
	About   string       `json:"about"` // its first sentence, unless that is its name
	State   WriteUpState `json:"state"`
	Open    int          `json:"open"` // proposals that nobody has decided about
	Shared  *Sharing     `json:"shared,omitzero"`
}

func entryOf(n Note) Entry {
	e := Entry{ID: n.ID, Name: n.Name, Project: n.Project, At: n.At, People: n.People, State: n.WriteUp.State, Shared: n.Shared}
	if about := headline.Sentence(n.Text); headline.Plain(about) != n.Name {
		e.About = about
	}
	for _, p := range n.Proposals {
		if p.Open() {
			e.Open++
		}
	}
	return e
}

// List returns the notes that have every word of the query in their title, their
// people, their text or their transcript, the latest first. Without a query it is all
// of them.
func (f Folder) List(query string) ([]Entry, error) {
	changing.Lock()
	defer changing.Unlock()
	notes, err := f.all()
	if err != nil {
		return nil, err
	}
	f.writeIndex(notes)
	words := strings.Fields(strings.ToLower(query))
	entries := []Entry{}
	for _, n := range notes {
		if f.matches(n, words) {
			entries = append(entries, entryOf(n))
		}
	}
	return entries, nil
}

// Undecided returns the notes with proposals that nobody has decided about, the latest first. It
// writes nothing and reads little of the others, so it can be called at any time.
func (f Folder) Undecided() ([]Entry, error) {
	changing.Lock()
	defer changing.Unlock()
	notes, err := f.having(func(id string) bool {
		var kept struct {
			Proposals []Proposal `json:"proposals"`
		}
		data, err := f.load(id, recordFile)
		// One that cannot be read has none, as in the list.
		return err == nil && data != "" && json.Unmarshal([]byte(data), &kept, jsonopt.Read) == nil && slices.ContainsFunc(kept.Proposals, Proposal.Open)
	})
	if err != nil {
		return nil, err
	}
	entries := make([]Entry, 0, len(notes))
	for _, n := range notes {
		entries = append(entries, entryOf(n))
	}
	return entries, nil
}

func (f Folder) matches(n Note, words []string) bool {
	if len(words) == 0 {
		return true
	}
	in := strings.ToLower(n.Title + "\n" + strings.Join(n.People, "\n") + "\n" + n.Text)
	missing := slices.DeleteFunc(slices.Clone(words), func(w string) bool { return wordplace.Index(in, w) >= 0 })
	if len(missing) == 0 || !n.Transcript {
		return len(missing) == 0
	}
	said, err := f.load(n.ID, transcriptFile)
	if err != nil {
		logger.Store.Warn("a transcript is not searched", "note", n.ID, "error", err)
		return false
	}
	said = strings.ToLower(said)
	return !slices.ContainsFunc(missing, func(w string) bool { return wordplace.Index(said, w) < 0 })
}

// index brings the list of the notes of a project up to date, with what people changed by
// hand, and returns the name of its file. It is empty when the project has no note. While
// all notes belong to it, that is the list of all.
func (f Folder) index(project string) string {
	changing.Lock()
	defer changing.Unlock()
	all := f.renewIndex()
	its := slices.DeleteFunc(slices.Clone(all), func(n Note) bool { return n.Project != project })
	switch len(its) {
	case 0:
		return ""
	case len(all):
		return IndexFile
	}
	name := "index-" + cmp.Or(project, "first") + ".md"
	f.writeList(name, its)
	return name
}

// renewIndex writes the list of all notes and returns them.
func (f Folder) renewIndex() []Note {
	notes, err := f.all()
	if err != nil {
		logger.Store.Warn("the list of notes for agents is not up to date", "error", err)
		return nil
	}
	f.writeIndex(notes)
	return notes
}

func (f Folder) writeIndex(notes []Note) { f.writeList(IndexFile, notes) }

// writeList writes a list of notes unless it is on the disk already. The notes are
// saved without it, so it is no reason for a change to fail.
func (f Folder) writeList(name string, notes []Note) {
	path := filepath.Join(f.dir, name)
	old, err := wholefile.Read(path)
	if len(notes) == 0 && err != nil {
		return
	}
	var b strings.Builder
	b.WriteString(indexHead)
	for _, n := range notes {
		e := entryOf(n)
		fmt.Fprintf(&b, "\n- %s [%s](<%s/%s>)", e.At.Local().Format(time.DateOnly), bracketed.Replace(e.Name), e.ID, textFile)
		if len(e.People) > 0 {
			fmt.Fprintf(&b, ", with %s", strings.Join(e.People, ", "))
		}
		if e.About != "" {
			fmt.Fprintf(&b, ": %s", e.About)
		}
	}
	b.WriteString("\n")
	if b.String() == string(old) {
		return
	}
	if err := wholefile.Write(path, []byte(b.String()), 0o600); err != nil {
		logger.Store.Warn("the list of notes for agents is not up to date", "error", err)
	}
}

var bracketed = strings.NewReplacer("[", `\[`, "]", `\]`)
