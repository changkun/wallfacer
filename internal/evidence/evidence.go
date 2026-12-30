// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package evidence knows what the agent of a task shows for each requirement: one thing that
// has to be true when the task is done. It is the word of the agent. Nothing here finds out
// whether it is right, and what the agent does not show counts as not checked.
package evidence

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/pkg/ansi"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// FileName is what the file is called that an agent hands in.
const FileName = "evidence.json"

// Limits of what an agent hands in. It is told all of them except mostKept.
const (
	// Most is how many requirements an agent is told to list beside those that it was given.
	Most = 12
	// MostPicture is how large a picture can be.
	MostPicture = 5 << 20
	// MostOutput is how many bytes of an output are kept, the last ones.
	MostOutput = 2 << 10
	MostSays   = 200
	// mostKept is how many are kept beside those that were given. It is more than the agent is
	// told, because one of the entries over that can say what was not checked.
	mostKept = 40
)

// Kind is how a requirement was checked.
//
//ts:export EvidenceKind
type Kind string

// The kinds of evidence.
const (
	Picture Kind = "picture" // of a screen
	Test    Kind = "test"    // a command that passes, and for a fault that failed before the change
	Output  Kind = "output"  // what any other command has printed
	None    Kind = "none"    // it was not checked
)

// An Entry is a requirement with what shows that it is met. The fields are those of the file
// that the agent writes.
//
//ts:export Requirement
type Entry struct {
	// Given is the number that it has among those that the task was given, from 1, and 0 for
	// one that the agent has found in the task.
	Given int    `json:"given,omitzero"`
	Says  string `json:"says"`
	By    Kind   `json:"by"`
	// File is the name of the picture.
	File string `json:"file,omitempty"`
	// Run is the command, After what it prints now and Before what it printed before the change.
	Run    string `json:"run,omitempty"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
	// Why is the reason why it was not checked, when there is one.
	Why string `json:"why,omitempty"`
	// Old is set when the files have changed since it was checked. The agent finds it in its file
	// and leaves it out of what it has checked again: a command can print the same twice.
	Old bool `json:"old,omitzero"`
}

// Count is how many requirements were checked on the files as they are, and how many were not.
//
//ts:export EvidenceCount
type Count struct {
	Shown      int `json:"shown,omitzero"`
	NotChecked int `json:"not_checked,omitzero"`
	// Nothing is set when files have changed and there is not even a requirement.
	Nothing bool `json:"nothing,omitzero"`
}

// LacksSomething reports whether something was not checked. Automation leaves such work to a
// person.
func (c Count) LacksSomething() bool { return c.NotChecked > 0 || c.Nothing }

// CountOf counts entries of work that has changed files.
func CountOf(entries []Entry) (c Count) {
	c.Nothing = len(entries) == 0
	for _, e := range entries {
		if e.By == None || e.Old {
			c.NotChecked++
		} else {
			c.Shown++
		}
	}
	return c
}

// Carry returns entries for the requirements that a task is given now. What was shown for one that
// it was given before stays with it under its new number, one that has nothing yet was not
// checked, and what the agent has found itself stays behind them.
func Carry(before []Entry, given []string) []Entry {
	entries := make([]Entry, 0, len(given)+len(before))
	for i, says := range given {
		found := false
		for _, e := range before {
			if e.Says == says {
				e.Given, found = i+1, true
				entries = append(entries, e)
			}
		}
		if !found {
			entries = append(entries, Entry{Given: i + 1, Says: says, By: None})
		}
	}
	for _, e := range before {
		if e.Given == 0 && !slices.Contains(given, e.Says) {
			entries = append(entries, e)
		}
	}
	return entries
}

// Handed is what an agent has handed in.
type Handed struct {
	// Question is what the agent asks the person before it goes on. The work is not finished
	// then, and nothing has to be shown.
	Question string
	// Entries are those that were given, in their order, and then the others. What an entry
	// lacks makes it one that was not checked.
	Entries []Entry
	// Pictures are the contents of the pictures, by the names in the entries.
	Pictures map[string][]byte
	// Missing says in a sentence for each requirement what the agent has not handed in.
	Missing []string
}

// Read reads the file of an agent. given are the requirements that it was told by number.
// picture returns the content of a file beside it, by the name that the agent has written.
func Read(content []byte, given []string, picture func(name string) ([]byte, error)) (Handed, error) {
	file, err := parse(content)
	if err != nil {
		return Handed{}, err
	}
	r := reader{given: given, picture: picture, Question: strings.TrimSpace(file.Question), Pictures: map[string][]byte{}}
	for _, e := range file.Requirements {
		r.add(e)
	}
	for i := range given {
		if !slices.ContainsFunc(r.Entries, func(e Entry) bool { return e.Given == i+1 }) {
			r.lacks(Entry{Given: i + 1, Says: given[i]}, "")
		}
	}
	slices.SortStableFunc(r.Entries, func(a, b Entry) int { return r.place(a) - r.place(b) })
	return r.Handed, nil
}

// written is the file as the agent has written it.
type written struct {
	Question     string  `json:"question"`
	Requirements []Entry `json:"requirements"`
}

func parse(content []byte) (file written, err error) {
	if err := json.Unmarshal(object(content), &file, jsonopt.Read); err != nil {
		return written{}, fmt.Errorf("read %s: %w", FileName, err)
	}
	return file, nil
}

// object returns the JSON object in a text, around which an agent can have written a fence.
func object(text []byte) []byte {
	from, to := bytes.IndexByte(text, '{'), bytes.LastIndexByte(text, '}')
	if from < 0 || to < from {
		return text
	}
	return text[from : to+1]
}

type reader struct {
	Handed

	given   []string
	picture func(name string) ([]byte, error)
	others  int
}

// place orders the given requirements by their number, and the others behind them.
func (r *reader) place(e Entry) int {
	if e.Given == 0 {
		return len(r.given) + 1
	}
	return e.Given
}

// meant returns which requirement an entry of the agent is for: one that was given, by its number,
// or the one that it says.
func meant(e Entry, given []string) (number int, says string) {
	if e.Given < 1 || e.Given > len(given) {
		return 0, short(e.Says)
	}
	return e.Given, given[e.Given-1]
}

func (r *reader) add(e Entry) {
	e.Given, e.Says = meant(e, r.given)
	if e.Given == 0 {
		if e.Says == "" || r.others >= mostKept {
			return
		}
		r.others++
	}
	is := Entry{Given: e.Given, Says: e.Says, By: Kind(strings.ToLower(strings.TrimSpace(string(e.By))))}
	switch is.By {
	case Picture:
		name, wrong := r.take(strings.TrimSpace(e.File))
		if wrong != "" {
			r.lacks(is, wrong)
			return
		}
		is.File = name
	case Test, Output:
		is.Run, is.After = end(e.Run), end(e.After)
		if is.Run == "" || is.After == "" {
			r.lacks(is, "The command or its output is missing.")
			return
		}
		if is.By == Test {
			is.Before = end(e.Before)
			if fails := failsWith(is.After); fails != "" {
				r.lacks(is, fmt.Sprintf("The test fails: %s", short(fails)))
				return
			}
		}
	case None:
		if is.Why = short(e.Why); is.Why == "" {
			r.lacks(is, "")
			return
		}
	default:
		r.lacks(is, "")
		return
	}
	is.Old = e.Old && is.By != None
	r.Entries = append(r.Entries, is)
}

// lacks adds a requirement as one that was not checked, with what is wrong when the agent has
// tried to show something.
func (r *reader) lacks(e Entry, wrong string) {
	r.Entries = append(r.Entries, Entry{Given: e.Given, Says: e.Says, By: None, Why: wrong})
	switch {
	case wrong != "":
	case e.By == None:
		wrong = "It does not say why it was not checked."
	case e.By != "":
		wrong = fmt.Sprintf("There is no %q for \"by\".", e.By)
	default:
		wrong = "It has no entry."
	}
	r.Missing = append(r.Missing, e.named()+": "+wrong)
}

// named is how an agent is told which requirement is meant.
func (e Entry) named() string {
	if e.Given == 0 {
		return e.Says
	}
	return fmt.Sprintf("%d. %s", e.Given, sanitize.Truncate(e.Says, MostSays))
}

// endings are the types of pictures that every browser shows and that cannot run anything.
var endings = map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "image/webp": ".webp", "image/gif": ".gif"}

// take keeps a picture under a name that is made of its content, so that another picture never
// has the address of an earlier one. Or it says what is wrong, for the person and the agent.
func (r *reader) take(file string) (name, wrong string) {
	if file == "" {
		return "", "The picture is missing."
	}
	content, err := r.picture(file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", fmt.Sprintf("The picture %s is missing.", file)
	case err != nil:
		return "", fmt.Sprintf("The picture %s could not be read.", file)
	case len(content) > MostPicture:
		return "", fmt.Sprintf("The picture %s is larger than %d MB.", file, MostPicture>>20)
	}
	ending, ok := endings[http.DetectContentType(content)]
	if !ok {
		return "", fmt.Sprintf("%s is no PNG, JPEG, WebP or GIF.", file)
	}
	sum := sha256.Sum256(content)
	name = hex.EncodeToString(sum[:12]) + ending
	r.Pictures[name] = content
	return name, ""
}

// short returns a text in one line of at most MostSays characters.
func short(text string) string {
	return sanitize.Truncate(strings.Join(strings.Fields(text), " "), MostSays)
}

// end returns the last part of what a program has printed, where its result is, from the
// beginning of a line on.
func end(text string) string {
	text = strings.TrimSpace(ansi.Plain(strings.ReplaceAll(text, "\r\n", "\n")))
	if len(text) <= MostOutput {
		return text
	}
	text = text[len(text)-MostOutput:]
	if _, after, ok := strings.Cut(text, "\n"); ok {
		return "…\n" + after
	}
	return "…" + strings.TrimLeftFunc(text, func(c rune) bool { return c == utf8.RuneError })
}

// Write returns the file of an agent with these entries, for it to go on with.
func Write(entries []Entry) ([]byte, error) {
	return json.Marshal(map[string][]Entry{"requirements": entries}, jsonopt.Write, jsontext.WithIndent("  "))
}

// Follow says which of the entries that come after before are old. changed says that the files
// have changed in between: what the agent has left as it was, it has not checked again. An entry
// that was old already is so until the agent changes it or takes the mark away, see [Mark].
func Follow(before, now []Entry, changed bool) {
	for i := range now {
		if now[i].By == None {
			continue
		}
		same := slices.IndexFunc(before, func(e Entry) bool {
			e.Old, e.Given = now[i].Old, now[i].Given // the number can be another one, and the requirement the same
			return e == now[i]
		})
		now[i].Old = same >= 0 && (now[i].Old || changed && !before[same].Old)
	}
}

// ToRepeat says in a sentence for each old entry what the agent has to do.
func ToRepeat(entries []Entry) (missing []string) {
	for _, e := range entries {
		if e.Old {
			missing = append(missing, e.named()+": The files have changed since it was checked.")
		}
	}
	return missing
}

// Mark returns the file of an agent with a mark at each entry that is old in entries, which have
// what was read from it. Everything else in it stays as the agent has written it.
func Mark(content []byte, given []string, entries []Entry) ([]byte, error) {
	file, err := parse(content)
	if err != nil {
		return nil, err
	}
	for i, e := range file.Requirements {
		number, says := meant(e, given)
		file.Requirements[i].Old = slices.ContainsFunc(entries, func(is Entry) bool { return is.Old && is.Given == number && is.Says == says })
	}
	return Write(file.Requirements)
}
