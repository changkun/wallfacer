// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package pullreview

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/ask"
	"latere.ai/x/wallfacer/internal/prompts"
)

// What an agent can get, in bytes unless it says otherwise.
const (
	mostRounds   = 6 // answers, of which the last has to end it
	mostWishes   = 10
	mostLines    = 400
	mostHits     = 60 // lines with the words of a search
	longestHit   = 240
	longestText  = 16 << 10 // of the author
	longestRules = 32 << 10
	longestFile  = 40 << 10 // of the change to a file that is there from the start
	longestDiff  = 160 << 10
	longestPart  = 48 << 10 // of what was asked for
	longestParts = 200 << 10
	mostNamed    = 200 // files whose change is left out
)

// A Subject is a pull request for those who read it.
type Subject struct {
	Title  string
	Author string
	Text   string
	Change Change
}

// A reader has what the agents know of a pull request, which grows as they ask for more.
type reader struct {
	Subject
	rules string
	files []fileChange
	parts []prompts.PullPart
	given []wish
	seen  int // the parts that were there when an agent was asked before
	size  int // of the parts
}

func newReader(ctx context.Context, s Subject) (*reader, error) {
	patch, err := s.Change.Patch(ctx)
	if err != nil {
		return nil, err
	}
	return &reader{Subject: s, files: split(patch), rules: cut(s.Change.rules(ctx), longestRules)}, nil
}

// cut leaves out the end of a long text, and says so.
func cut(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	return sanitize.TruncateBytes(text, limit) + "\n[The rest is left out.]"
}

// data is what an agent gets, who can ask for something as often as more says.
func (r *reader) data(more int, wrong string) prompts.PullData {
	d := prompts.PullData{
		Mark: ask.Mark(), Title: r.Title, Author: r.Author, Text: cut(r.Text, longestText), Rules: r.rules,
		Parts: slices.Clone(r.parts), More: more, Wrong: wrong, MostWishes: mostWishes, MostLines: mostLines, MostFindings: mostFindings,
	}
	for i := r.seen; i < len(d.Parts); i++ {
		d.Parts[i].New = true
	}
	room := longestDiff
	for _, f := range r.files {
		if len(f.numbered) > min(longestFile, room) {
			d.Left = append(d.Left, f.path)
			continue
		}
		room -= len(f.numbered)
		d.Files = append(d.Files, prompts.PullPart{Name: f.path, Text: f.numbered})
	}
	if more := len(d.Left) - mostNamed; more > 0 {
		d.Left = append(d.Left[:mostNamed], fmt.Sprintf("and %d more", more))
	}
	return d
}

// A wish is what an agent wants to see. One of Read, Search and Diff is set.
type wish struct {
	Read   string `json:"read"`
	From   int    `json:"from"`
	To     int    `json:"to"`
	Search string `json:"search"`
	Diff   string `json:"diff"`
}

// give adds what an agent wants to what it knows. It is false when that was there already.
func (r *reader) give(ctx context.Context, wishes []wish) bool {
	some := false
	r.seen = len(r.parts)
	for _, w := range wishes[:min(len(wishes), mostWishes)] {
		if slices.Contains(r.given, w) {
			continue
		}
		some, r.given = true, append(r.given, w)
		part := r.partFor(ctx, w)
		part.Text = cut(part.Text, longestPart)
		r.parts, r.size = append(r.parts, part), r.size+len(part.Text)
	}
	return some
}

// partFor returns what is there for a wish, or why there is nothing.
func (r *reader) partFor(ctx context.Context, w wish) prompts.PullPart {
	switch {
	case w.Search != "":
		return r.hits(ctx, w.Search)
	case w.Diff != "":
		part := prompts.PullPart{Name: "The change to " + w.Diff, Text: "It is not one of the changed files."}
		if i := slices.IndexFunc(r.files, func(f fileChange) bool { return f.path == inside(w.Diff) }); i >= 0 {
			part.Text = r.files[i].numbered
		}
		return part
	}
	return r.lines(ctx, w)
}

func (r *reader) hits(ctx context.Context, words string) prompts.PullPart {
	part := prompts.PullPart{Name: fmt.Sprintf("Lines with %q", words)}
	found, err := r.Change.find(ctx, words)
	switch {
	case err != nil:
		part.Text = "The search failed."
	case len(found) == 0:
		part.Text = "There are none."
	}
	for i, line := range found[:min(len(found), mostHits)] {
		found[i] = sanitize.Truncate(line, longestHit)
	}
	if more := len(found) - mostHits; more > 0 {
		found = append(found[:mostHits], fmt.Sprintf("[%d more are left out.]", more))
	}
	part.Text += strings.Join(found, "\n")
	return part
}

func (r *reader) lines(ctx context.Context, w wish) prompts.PullPart {
	part := prompts.PullPart{Name: w.Read}
	text, folder, err := r.Change.file(ctx, r.Change.head, w.Read)
	switch {
	case err != nil:
		part.Text = "It cannot be read: " + err.Error() + "."
		return part
	case folder:
		part.Name, part.Text = "The folder "+w.Read, text
		return part
	case text == "":
		part.Text = "It is empty."
		return part
	}
	all := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	from := min(max(w.From, 1), len(all))
	to := min(max(w.To, from), len(all), from+mostLines-1)
	if w.To == 0 {
		to = min(len(all), from+mostLines-1)
	}
	part.Name = fmt.Sprintf("%s, lines %d to %d of %d", w.Read, from, to, len(all))
	var out strings.Builder
	for i, line := range all[from-1 : to] {
		fmt.Fprintf(&out, "%6d %s\n", from+i, line)
	}
	part.Text = strings.TrimSuffix(out.String(), "\n")
	return part
}

// An answer is what an agent says in the end, or what it wants to see before.
type answer interface {
	wants() []wish
}

var errNoMore = errors.New("it asks for more, which is not possible any more. Answer with what you know")

// talk asks an agent until it says what it has to say. The error of check is in words that the
// agent can act on.
func talk[A answer](ctx context.Context, r *reader, agent ask.Agent, prompt func(prompts.PullData) string, check func(A) error) (A, error) {
	r.seen = len(r.parts)
	for more := mostRounds - 1; ; more-- {
		if r.size > longestParts {
			more = 0
		}
		said, err := ask.For(ctx, agent, func(wrong string) string { return prompt(r.data(more, wrong)) }, func(text string) (A, error) {
			a, err := ask.Decode[A](text)
			switch {
			case err != nil:
				return a, err
			case len(a.wants()) == 0:
				return a, check(a)
			case more == 0:
				return a, errNoMore
			}
			return a, nil
		})
		if err != nil || len(said.wants()) == 0 {
			return said, err
		}
		if !r.give(ctx, said.wants()) {
			more = 1 // it goes in circles, so the next answer is its last
		}
	}
}
