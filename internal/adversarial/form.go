// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package adversarial

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/sentence"
	"latere.ai/x/wallfacer/internal/review"
)

// Both sides answer in lines that begin with a word of the form, see [reviewForm], [decideForm]
// and [answerForm]. What follows such a line belongs to it. Around the word can be what models
// like to put there: marks of a heading, a list or bold text. A quote is no answer.
const (
	begins = `(?i)^[^\pL\pN\n>]*(?:\d+[.)][^\pL\pN\n>]*)?`
	names  = `[^\pL\pN]+(F\d+(?:[^\pL\pN:.–—-]+(?:and[^\pL\pN]+)?F\d+)*)`
	ends   = "[\\])*_` \t]*(?:[:–—][* \t]*|[-.][ \t]+|\\.?$)(.*)$"
)

var (
	faultLine  = regexp.MustCompile(begins + `fault(?:[ \t#]*\d+)?` + ends)
	decideLine = regexp.MustCompile(begins + `(fault|keep|withdraw)[sn]?` + names + ends)
	fieldLine  = regexp.MustCompile(begins + "(where|shown)[*_` \t]*:[* \t]*(.*)$")
	answerLine = regexp.MustCompile(begins + `(agree|concede|rebut|push-back)` + names + ends)
	likeFault  = regexp.MustCompile(`(?i)^[^\pL\pN\n]*(?:\d+[.)][^\pL\pN\n]*)?fault\b`)
	noFaults   = regexp.MustCompile(begins + `no faults?(?: found)?[^\pL\pN\n]*$`)

	fence      = regexp.MustCompile("^[ \t]*(?:```+|~~~+)[^` \t]*[ \t]*$")
	words      = regexp.MustCompile(`[\pL\pN]`)
	noSentence = regexp.MustCompile(`(?i)^(?:none|nothing|no faults?)(?: found)?\W*$|^n/a\W*$`)
	eachName   = regexp.MustCompile(`(?i)F\d+`)
)

// verb is what a reviewer does with a point.
type verb string

const (
	naming      verb = "FAULT"
	keeping     verb = "KEEP"
	withdrawing verb = "WITHDRAW"
)

// point is what a reviewer says about one fault, or about several that it names.
type point struct {
	verb  verb
	names []string
	says  string // the first paragraph
	more  string // what follows it
	where string
	shown string
}

// proof returns how a fault is seen that was seen in another way before.
func (p point) proof(before string) string {
	if p.shown == "" {
		return paragraphs(before, p.more)
	}
	return paragraphs(p.more, p.shown)
}

// about returns the point in the form.
func (p point) about(name string) string {
	said := string(p.verb) + " " + name + ": " + p.says
	if p.where != "" {
		said += "\nWHERE: " + p.where
	}
	if shown := p.proof(""); shown != "" {
		said += "\nSHOWN: " + shown
	}
	return said
}

// read returns what the reviewer says about the faults. The error is what is wrong with the
// answer, for the reviewer. "No fault" is only what says so in the words of the form, and nothing
// that a person would have to guess is a reason to let work through.
func (e *exchange) read(text string) ([]point, error) {
	lines := linesOf(text)
	if len(lines) == 0 {
		return nil, errors.New("it is empty")
	}
	points := e.pointsIn(lines)
	decided := false
	for _, p := range points {
		if p.verb == naming && p.says == "" {
			return nil, errors.New("a line with FAULT: has no sentence")
		}
		for _, name := range p.names {
			if len(e.named([]string{name})) == 0 {
				return nil, fmt.Errorf("there is no fault %s", name)
			}
		}
		decided = true
	}
	open := e.open()
	switch {
	case decided:
		return points, nil
	case len(open) > 0:
		return nil, fmt.Errorf("no line begins with KEEP or WITHDRAW and the name of an open fault, and %s must be decided", sentence.List(open, "and"))
	case slices.ContainsFunc(lines, unclear):
		return nil, errors.New("a line begins with FAULT and has no colon after it, or is a quote")
	case saysNone(lines):
		return nil, nil
	}
	return nil, errors.New("no line begins with FAULT:, and neither its first nor its last line has only the words NO FAULTS")
}

// linesOf returns the lines of an answer without those of a code fence, which can be around the
// whole answer as well as around a command in it.
func linesOf(text string) []string {
	lines := strings.Split(strings.ReplaceAll(strings.TrimSpace(text), "\r\n", "\n"), "\n")
	lines = slices.DeleteFunc(lines, fence.MatchString)
	if !slices.ContainsFunc(lines, words.MatchString) {
		return nil
	}
	return lines
}

// saysNone reports whether the first or the last line says that there is no fault. One between
// others can be about something else, such as a text that the reviewer has read.
func saysNone(lines []string) bool {
	written := slices.DeleteFunc(slices.Clone(lines), func(line string) bool { return !words.MatchString(line) })
	return noFaults.MatchString(written[0]) || noFaults.MatchString(written[len(written)-1])
}

// unclear reports whether a line could name a fault, and is not in the form. Beside it, the words
// for no fault are no answer.
func unclear(line string) bool { return likeFault.MatchString(line) && !faultLine.MatchString(line) }

// pointsIn returns the points in the lines of an answer. A second WHERE or SHOWN for the same
// fault is text, such as a line of a program.
func (e *exchange) pointsIn(lines []string) []point {
	var points []point
	var into *string
	for _, line := range lines {
		if p, ok := e.pointAt(line); ok {
			points = append(points, p)
			into = &points[len(points)-1].says
			continue
		}
		if into == nil || noFaults.MatchString(line) {
			continue
		}
		if m := fieldLine.FindStringSubmatch(line); m != nil {
			p := &points[len(points)-1]
			field := &p.where
			if strings.EqualFold(m[1], "shown") {
				field = &p.shown
			}
			if *field == "" {
				into, line = field, m[2]
			}
		}
		*into += "\n" + line
	}
	for i := range points {
		points[i].tidy()
	}
	return slices.DeleteFunc(points, func(p point) bool { return p.verb == naming && noSentence.MatchString(p.says) })
}

// pointAt returns the point that begins with a line. A new fault can have a number of the
// reviewer, but its name is given to it here.
func (e *exchange) pointAt(line string) (point, bool) {
	if m := decideLine.FindStringSubmatch(line); m != nil {
		p := point{verb: verb(strings.ToUpper(m[1])), names: namesIn(m[2]), says: m[3]}
		if p.verb == naming {
			if p.verb = keeping; len(e.named(p.names)) == 0 {
				p.verb, p.names = naming, nil
			}
		}
		return p, true
	}
	if m := faultLine.FindStringSubmatch(line); m != nil {
		return point{verb: naming, says: m[1]}, true
	}
	return point{}, false
}

func namesIn(text string) []string { return eachName.FindAllString(strings.ToUpper(text), -1) }

// tidy brings what was read into its fields. A fault without a sentence has that of how it is seen.
func (p *point) tidy() {
	p.says, p.more = firstOf(p.says)
	p.where, _, _ = strings.Cut(strings.TrimSpace(p.where), "\n")
	p.where, p.shown = strings.Trim(p.where, "`* \t"), strings.TrimSpace(p.shown)
	if p.verb == naming && p.says == "" {
		p.says, p.shown = firstOf(p.shown)
	}
	p.says = strings.Trim(p.says, "* \t")
}

// firstOf returns the first paragraph of a text, and the others.
func firstOf(text string) (first, rest string) {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			return strings.Join(lines[:i], "\n"), strings.TrimSpace(strings.Join(lines[i:], "\n"))
		}
	}
	return strings.Join(lines, "\n"), ""
}

func paragraphs(all ...string) string {
	return strings.Join(slices.DeleteFunc(all, func(s string) bool { return s == "" }), "\n\n")
}

// place is a file with a line, as in main.go:3, main.go#L3 and main.go, line 3.
var place = regexp.MustCompile("(?i)^(.+?)[`*]*(?::|#L|,?[ \t]+lines?[ \t]+)(\\d+)")

// placeIn returns the file and the line of a place.
func placeIn(where string) (file string, line int) {
	if m := place.FindStringSubmatch(where); m != nil {
		where = m[1]
		line, _ = strconv.Atoi(m[2]) // it has digits only, and one that is too long is no line
	}
	return review.File(where), line
}

// reply is what the author has said to a fault.
type reply struct {
	agrees bool
	says   string
}

// repliesIn returns the last reply to each fault by its name.
func repliesIn(text string) map[string]reply {
	to := map[string]reply{}
	var about []string
	for _, line := range linesOf(text) {
		if m := answerLine.FindStringSubmatch(line); m != nil {
			about = namesIn(m[2])
			agrees := slices.Contains([]string{"agree", "concede"}, strings.ToLower(m[1]))
			for _, name := range about {
				to[name] = reply{agrees: agrees}
			}
			line = m[3]
		}
		for _, name := range about {
			r := to[name]
			r.says += "\n" + line
			to[name] = r
		}
	}
	for name, r := range to {
		r.says = review.Sentence(strings.TrimLeft(r.says, "* \t\n"))
		to[name] = r
	}
	return to
}
