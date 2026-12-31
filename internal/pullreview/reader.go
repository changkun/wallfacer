// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package pullreview

import (
	"context"
	"fmt"
	"slices"

	"latere.ai/x/wallfacer/internal/ask"
	"latere.ai/x/wallfacer/internal/codebase"
	"latere.ai/x/wallfacer/internal/prompts"
)

// What an agent can get, in bytes unless it says otherwise.
const (
	mostRounds   = 6 // answers, of which the last has to end it
	mostWishes   = 10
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
	return &reader{Subject: s, files: split(patch), rules: codebase.Cut(s.Change.rules(ctx), longestRules)}, nil
}

// data is what an agent gets, who can ask for something as often as more says.
func (r *reader) data(more int, wrong string) prompts.PullData {
	d := prompts.PullData{
		Mark: ask.Mark(), Title: r.Title, Author: r.Author, Text: codebase.Cut(r.Text, longestText), Rules: r.rules,
		Parts: slices.Clone(r.parts), More: more, Wrong: wrong, MostWishes: mostWishes, MostLines: codebase.MostLines, MostFindings: mostFindings,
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
		part.Text = codebase.Cut(part.Text, longestPart)
		r.parts, r.size = append(r.parts, part), r.size+len(part.Text)
	}
	return some
}

// partFor returns what is there for a wish, or why there is nothing.
func (r *reader) partFor(ctx context.Context, w wish) prompts.PullPart {
	var part prompts.PullPart
	switch {
	case w.Search != "":
		part.Name, part.Text = r.Change.after().Hits(ctx, w.Search)
	case w.Diff != "":
		part = prompts.PullPart{Name: "The change to " + w.Diff, Text: "It is not one of the changed files."}
		if i := slices.IndexFunc(r.files, func(f fileChange) bool { return f.path == codebase.Inside(w.Diff) }); i >= 0 {
			part.Text = r.files[i].numbered
		}
	default:
		part.Name, part.Text = r.Change.after().Lines(ctx, w.Read, w.From, w.To)
	}
	return part
}

// talk asks an agent until it says what it has to say. The error of check is in words that the
// agent can act on.
func talk[A ask.Wanting[wish]](ctx context.Context, r *reader, agent ask.Agent, prompt func(prompts.PullData) string, check func(A) error) (A, error) {
	r.seen = len(r.parts)
	return ask.InRounds(ctx, agent, mostRounds,
		func(more int, wrong string) string { return prompt(r.data(more, wrong)) },
		func(wishes []wish) (some, full bool) { some = r.give(ctx, wishes); return some, r.size > longestParts }, check)
}
