// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package parts

import (
	"cmp"
	"encoding/json/jsontext"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/evidence"
	"latere.ai/x/wallfacer/internal/pkg/digraph"
	"latere.ai/x/wallfacer/internal/pkg/sentence"
)

// longestQuote is how much of what the lead has written stands in a sentence, in characters.
const longestQuote = 60

var goodName = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)

// A check goes through a file and collects what is wrong.
type check struct {
	is   written
	lead Lead

	present  map[string]Present
	inFile   map[string]bool // the names of its parts
	cancels  map[string]bool // the names that it cancels and can cancel
	waitsFor map[string][]string
	unclear  bool // who waits for whom cannot be told, so nothing is said about it

	plan     Plan
	mistakes []string
}

func newCheck(is written, lead Lead) *check {
	c := &check{is: is, lead: lead, present: map[string]Present{}, inFile: map[string]bool{}, cancels: map[string]bool{}, waitsFor: map[string][]string{}}
	for _, p := range lead.Parts {
		c.present[p.Name], c.waitsFor[p.Name] = p, p.After
	}
	for _, e := range is.Parts {
		c.inFile[strings.TrimSpace(e.Name)] = true
	}
	for _, n := range is.Cancel {
		if n = strings.TrimSpace(n); !c.inFile[n] && c.present[n].State != Done {
			c.cancels[n] = true
		}
	}
	return c
}

func (c *check) say(format string, about ...any) {
	c.mistakes = append(c.mistakes, fmt.Sprintf(format, about...))
}

// quoted returns what the lead has written, so that it fits into a sentence.
func quoted(text string) string { return strconv.Quote(sanitize.Truncate(oneLine(text), longestQuote)) }

func allQuoted(names []string) []string {
	all := make([]string, len(names))
	for i, n := range names {
		all[i] = quoted(n)
	}
	return all
}

func (c *check) all() {
	c.unknown("the plan", c.is.Unknown, fieldsOf(c.is))
	if len(c.is.Parts)+len(c.is.Cancel) == 0 {
		if len(c.mistakes) == 0 {
			c.say("The plan is empty.")
		}
		return
	}
	if n := len(c.is.Parts); n > Most { // the rest is not looked at: a file can have any length
		c.say("The plan has %d parts. One file can have %d.", n, Most)
		return
	}
	for _, e := range c.is.Parts {
		c.part(e)
	}
	c.cancel()
	if !c.unclear {
		c.circles()
	}
	if !c.unclear && len(c.lead.Parts) == 0 && len(c.plan.Parts) > 0 && !c.twoAtOnce() {
		c.say("No two parts can run at the same time. Do it yourself, or split it so that two can.")
	}
}

// unknown names the fields that nobody reads. Without this, a part whose "after" was called
// something else would start too early, and only its work would show it.
func (c *check) unknown(where string, fields map[string]jsontext.Value, known []string) {
	for _, field := range slices.Sorted(maps.Keys(fields)) {
		c.say("There is no field %s in %s. There are: %s.", quoted(field), where, strings.Join(allQuoted(known), ", "))
	}
}

func (c *check) part(e entry) {
	n := strings.TrimSpace(e.Name)
	before, isThere := c.present[n]
	switch {
	case slices.ContainsFunc(c.plan.Parts, func(p Part) bool { return p.Name == n }):
		c.unclear = true
		if twice := fmt.Sprintf("Two parts have the name %s.", quoted(n)); !slices.Contains(c.mistakes, twice) {
			c.say("%s", twice)
		}
		return
	case isThere && before.State == Done:
		c.say("%s is done and cannot change. Add a part with another name.", quoted(n))
		return
	case isThere && before.State == Cancelled:
		c.say("%s was cancelled and cannot change. Add a part with another name.", quoted(n))
		return
	case n == NameOfLead:
		c.say("%s is the name of the agent that splits the work. Use another one.", quoted(n))
	case !goodName.MatchString(n):
		c.say(`%s cannot be a name. Use 1 to 40 of the characters a–z, 0–9 and "-".`, quoted(n))
	}
	c.unknown(quoted(n), e.Unknown, fieldsOf(e))
	p := e.over(before.Part)
	c.reviewed(&p, e)
	c.worker(&p)
	c.text(p)
	c.after(p)
	if isThere {
		c.begun(p, before)
	}
	c.plan.Parts, c.waitsFor[n] = append(c.plan.Parts, p), p.After
}

// begun looks at what cannot change in a part that has begun. Its copy was made from what was
// there then. Who works in it can change, but not in the middle of a turn.
func (c *check) begun(p Part, before Present) {
	sameTask := p.Reads == before.Reads && p.Review == before.Review && slices.Equal(p.After, before.After)
	switch {
	case before.State == Working && (!sameTask || p.Agent != before.Agent || p.Size != before.Size):
		c.say(`%s is at work. Only its "do" and "done" can change now.`, quoted(p.Name))
	case before.State == Halted && !sameTask:
		c.say(`%s has begun. Its "after", "reads" and "review" cannot change.`, quoted(p.Name))
	}
}

func (c *check) text(p Part) {
	switch {
	case p.Do == "":
		c.say(`%s has no "do".`, quoted(p.Name))
	case len(p.Do) > constants.MaxLetterBytes:
		c.say(`The "do" of %s is longer than %d KB. Name a file in place of its content.`, quoted(p.Name), constants.MaxLetterBytes>>10)
	}
	switch {
	case len(p.Done) == 0 && !p.Reads:
		c.say(`%s changes files and has no "done". Add at least one requirement.`, quoted(p.Name))
	case len(p.Done) > evidence.Most, slices.ContainsFunc(p.Done, func(r string) bool { return utf8.RuneCountInString(r) > evidence.MostSays }):
		c.say("%s has more than %d requirements, or one longer than %d characters.", quoted(p.Name), evidence.Most, evidence.MostSays)
	}
	if p.Size != "" && p.Size != Small {
		c.say(`The "size" of %s can only be %q, or "" for the model of the task.`, quoted(p.Name), Small)
	}
}

// reviewed gives a part its method of review.
func (c *check) reviewed(p *Part, e entry) {
	asked := e.Review != nil && p.Review != ""
	switch {
	case p.Reads && asked:
		c.say(`%s changes nothing, so it has no "review".`, quoted(p.Name))
	case p.Reads:
		p.Review = ""
	case p.Review == "":
		p.Review = first(c.lead.Methods)
	case asked && !slices.Contains(c.lead.Methods, p.Review):
		c.say(`The "review" of %s can be %s.`, quoted(p.Name), sentence.List(allQuoted(c.lead.Methods), "or"))
	case asked && slices.Contains(c.lead.NotHere, p.Review):
		c.say("%s does not work on Windows.", quoted(p.Review))
	}
}

func first(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return names[0]
}

// worker gives a part its agent.
func (c *check) worker(p *Part) {
	names := make([]string, len(c.lead.Agents))
	for i, a := range c.lead.Agents {
		names[i] = a.Name
	}
	p.Agent = cmp.Or(p.Agent, first(names))
	switch at := slices.Index(names, p.Agent); {
	case at < 0:
		c.say(`%s has the agent %s. There are: %s.`, quoted(p.Name), quoted(p.Agent), strings.Join(allQuoted(names), ", "))
	case c.lead.Agents[at].Reads && !p.Reads:
		c.say("%s changes files, and the agent %s only reads.", quoted(p.Name), quoted(p.Agent))
	}
}

// after looks at the parts that one comes after.
func (c *check) after(p Part) {
	for _, n := range p.After {
		before, isThere := c.present[n]
		switch {
		case !isThere && !c.inFile[n]:
			c.unclear = true
			c.say("%s comes after %s, and there is no such part.", quoted(p.Name), quoted(n))
		case c.cancels[n], isThere && before.State == Cancelled && !c.inFile[n]:
			c.say("%s comes after %s, which was cancelled.", quoted(p.Name), quoted(n))
		}
	}
}

func (c *check) cancel() {
	for _, n := range each(c.is.Cancel, strings.TrimSpace) {
		p, isThere := c.present[n]
		switch {
		case c.inFile[n]:
			c.say(`%s is in "parts" and in "cancel".`, quoted(n))
		case !isThere:
			c.say(`"cancel" has %s, and there is no such part.`, quoted(n))
		case p.State == Done:
			c.say("%s is done and cannot be cancelled.", quoted(n))
		case p.State != Cancelled:
			c.plan.Cancel = append(c.plan.Cancel, n)
			c.left(n)
		}
	}
}

// left names the parts that could never begin without the one that is cancelled.
func (c *check) left(cancelled string) {
	for _, p := range c.lead.Parts {
		if p.State == Queued && slices.Contains(p.After, cancelled) && !c.inFile[p.Name] && !c.cancels[p.Name] {
			c.say("%s comes after %s, which was cancelled.", quoted(p.Name), quoted(cancelled))
		}
	}
}

// circles names the parts of the file that wait for each other, once for each circle.
func (c *check) circles() {
	named, holdsUp := map[string]bool{}, digraph.Reverse(c.waitsFor)
	for _, p := range c.plan.Parts {
		if named[p.Name] {
			continue
		}
		circle, behind := []string{p.Name}, digraph.Reachable(holdsUp, p.Name)
		for n := range digraph.Reachable(c.waitsFor, p.Name) {
			if behind[n] {
				circle = append(circle, n)
			}
		}
		slices.Sort(circle[1:])
		for _, n := range circle {
			named[n] = true
		}
		switch {
		case len(circle) > 1:
			c.unclear = true
			c.say("%s wait for each other.", sentence.List(allQuoted(circle), "and"))
		case slices.Contains(p.After, p.Name):
			c.unclear = true
			c.say("%s waits for itself.", quoted(p.Name))
		}
	}
}

// twoAtOnce reports whether two parts of the file do not wait for each other. A part that only
// reads can also be the only one, for somebody who looks at the work without having done it.
func (c *check) twoAtOnce() bool {
	parts := c.plan.Parts
	if len(parts) == 1 {
		return parts[0].Reads
	}
	holdsUp := digraph.Reverse(c.waitsFor)
	for _, p := range parts {
		if len(digraph.Reachable(c.waitsFor, p.Name))+len(digraph.Reachable(holdsUp, p.Name)) < len(parts)-1 {
			return true
		}
	}
	return false
}
