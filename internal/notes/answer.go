// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notes

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"latere.ai/x/wallfacer/internal/ask"
)

// An answer is the form in which an agent writes a note up, see note.tmpl.
type answer struct {
	Title     string     `json:"title"`
	Summary   []string   `json:"summary"`
	Decisions []decision `json:"decisions"`
	Questions []string   `json:"questions"`
	Todo      []toDo     `json:"todo"`
}

type decision struct {
	Text string `json:"text"`
	By   string `json:"by"`
}

type toDo struct {
	Title  string `json:"title"`
	Prompt string `json:"prompt"`
	For    string `json:"for"`
	Kind   Kind   `json:"kind"`
	Source string `json:"source"`
	Same   string `json:"same"` // the label of what there is already
}

// What fits into an answer.
const (
	mostSentences = 5
	mostEntries   = 50
	longestTitle  = 150
	longestPrompt = 10_000
	longestEntry  = 2000
)

// parseAnswer reads an answer and reports what does not fit the form, in words that the
// agent can act on.
func parseAnswer(text string, known []Link) (answer, error) {
	a, err := ask.Decode[answer](text)
	if err != nil {
		return answer{}, err
	}
	a.tidy()
	labels := labelsOf(known)
	if err := a.check(labels); err != nil {
		return answer{}, err
	}
	a.spellOut(labels, known)
	return a, nil
}

var label = regexp.MustCompile(`known-(?:task|spec)-\d+`)

// spellOut puts the title of a task or spec in place of its label, which nobody but the agent
// knows. A source stays as it is, because it is a quote.
func (a *answer) spellOut(labels []string, known []Link) {
	title := func(s *string) {
		*s = label.ReplaceAllStringFunc(*s, func(found string) string {
			if k := slices.Index(labels, found); k >= 0 {
				return "“" + oneLine(known[k].Title) + "”"
			}
			return found
		})
	}
	title(&a.Title)
	for i := range a.Summary {
		title(&a.Summary[i])
	}
	for i := range a.Decisions {
		title(&a.Decisions[i].Text)
	}
	for i := range a.Questions {
		title(&a.Questions[i])
	}
	for i := range a.Todo {
		title(&a.Todo[i].Title)
		title(&a.Todo[i].Prompt)
	}
}

// tidy makes one line of everything that is one in the note. A line that began with "#"
// would be a heading.
func (a *answer) tidy() {
	line := func(s *string) { *s = strings.TrimLeft(oneLine(*s), "# ") }
	line(&a.Title)
	for i := range a.Summary {
		line(&a.Summary[i])
	}
	for i := range a.Decisions {
		line(&a.Decisions[i].Text)
		line(&a.Decisions[i].By)
	}
	for i := range a.Questions {
		line(&a.Questions[i])
	}
	for i := range a.Todo {
		t := &a.Todo[i]
		line(&t.Title)
		line(&t.For)
		line(&t.Source)
		t.Prompt, t.Same = strings.TrimSpace(t.Prompt), strings.TrimSpace(t.Same)
	}
}

func (a *answer) check(labels []string) error {
	if n := len(a.Summary); n == 0 || n > mostSentences {
		return fmt.Errorf(`"summary" has %d sentences, and it has to have one to %d`, n, mostSentences)
	}
	errs := []error{fits("title", a.Title, longestTitle)}
	for name, n := range map[string]int{"decisions": len(a.Decisions), "questions": len(a.Questions), "todo": len(a.Todo)} {
		if n > mostEntries {
			errs = append(errs, fmt.Errorf("%q has %d entries, and at most %d fit", name, n, mostEntries))
		}
	}
	for _, s := range a.Summary {
		errs = append(errs, fits("summary", s, longestEntry))
	}
	for _, d := range a.Decisions {
		errs = append(errs, fits("text", d.Text, longestEntry))
	}
	for _, q := range a.Questions {
		errs = append(errs, fits("questions", q, longestEntry))
	}
	for _, t := range a.Todo {
		errs = append(errs, fits("title", t.Title, longestTitle), fits("prompt", t.Prompt, longestPrompt), fits("source", t.Source, longestEntry))
		if t.Kind != KindTask && t.Kind != KindSpec {
			errs = append(errs, fmt.Errorf(`"kind" is %q, and it has to be "task" or "spec"`, t.Kind))
		}
		if t.Same != "" && !slices.Contains(labels, t.Same) {
			errs = append(errs, fmt.Errorf(`"same" is %q, which is no label in the list`, t.Same))
		}
	}
	return errors.Join(errs...)
}

// fits reports a text that is missing or too long.
func fits(name, text string, most int) error {
	switch n := utf8.RuneCountInString(text); {
	case n == 0:
		return fmt.Errorf("a %q is empty", name)
	case n > most:
		return fmt.Errorf("a %q has %d letters, and at most %d fit", name, n, most)
	}
	return nil
}

// text writes an answer as a person reads it. A part without anything is left out.
func (a *answer) text() string {
	var b strings.Builder
	b.WriteString(summary + "\n\n" + strings.Join(a.Summary, " ") + "\n")
	list := func(title string, entries []string) {
		if len(entries) > 0 {
			b.WriteString("\n## " + title + "\n\n- " + strings.Join(entries, "\n- ") + "\n")
		}
	}
	var decided, todo []string
	for _, d := range a.Decisions {
		if d.By != "" {
			d.Text += " (" + d.By + ")"
		}
		decided = append(decided, d.Text)
	}
	for _, t := range a.Todo {
		if t.For != "" {
			t.Title = t.For + ": " + t.Title
		}
		todo = append(todo, t.Title)
	}
	list("Decisions", decided)
	list("Open questions", a.Questions)
	list("To do", todo)
	return strings.TrimSpace(b.String())
}
