// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package comments

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"latere.ai/x/wallfacer/internal/speccomment"
)

// Placed is a thread with where its lines are now.
type Placed struct {
	Thread
	// At are the lines, or none when they are not found.
	At Lines
	// Now is what they say, or what they said when they are not found.
	Now string
}

// Place finds the lines of a thread in the text of its file.
func Place(t Thread, text string) Placed {
	at, found := Find(text, t.Anchor)
	if !found {
		return Placed{Thread: t, Now: t.Anchor.ExactText}
	}
	return Placed{Thread: t, At: at, Now: rawRange(bodyLines(text), at.From, at.To)}
}

// Below returns the thread where the text that it was looked for in begins after some lines.
func (t Placed) Below(lines int) Placed {
	if t.At.From > 0 {
		t.At.From, t.At.To = t.At.From+lines, t.At.To+lines
	}
	return t
}

// Ask puts the threads of a message into words, with numbers from first on.
func Ask(threads []Placed, first int) []Asked {
	asked := make([]Asked, len(threads))
	for i, t := range threads {
		no, upto := first+i, ""
		for _, c := range t.Said {
			if !c.Agent {
				upto = c.ID
			}
		}
		asked[i] = Asked{No: no, Thread: t.ID, Since: t.Sent, Upto: upto, Words: fmt.Sprintf("**Comment %d** on %s\n\n%s", no, t.place(), t.conversation())}
	}
	return asked
}

// Say puts what is asked below a text, which can be empty.
func Say(text string, asked []Asked) string {
	parts := []string{text}
	for _, a := range asked {
		parts = append(parts, a.Words)
	}
	return strings.TrimSpace(strings.Join(parts, "\n\n"))
}

// Numbers returns what is kept of threads once their words are said.
func Numbers(asked []Asked) []Asked {
	var kept []Asked
	for _, a := range asked {
		kept = append(kept, Asked{No: a.No, Thread: a.Thread})
	}
	return kept
}

// Next returns the first number that none of the threads has.
func Next(asked []Asked) int {
	next := 1
	for _, a := range asked {
		next = max(next, a.No+1)
	}
	return next
}

// mostQuoted is how many lines of a file stand in a message. The agent has the file.
const mostQuoted = 20

// place says which lines the thread is about.
func (t Placed) place() string {
	file := code(t.Path)
	if t.Folder != "" {
		file = code(t.Folder + "/" + t.Path)
	}
	switch {
	case t.At.From == 0:
		file += ", on lines that are not there any more"
	case t.At.count() > 1:
		file += fmt.Sprintf(", lines %d to %d", t.At.From, t.At.To)
	default:
		file += fmt.Sprintf(", line %d", t.At.From)
	}
	if t.Removed {
		file += " of the file before your changes"
	}
	lines := strings.Split(strings.TrimRight(t.Now, "\r\n"), "\n")
	if len(lines) == 1 {
		if said := strings.TrimSpace(lines[0]); said != "" {
			file += ", " + code(said)
		}
		return file + ":"
	}
	rest := ""
	if len(lines) > mostQuoted {
		lines, rest = lines[:mostQuoted], "\n…" // utf8-safe: element slice, not a string
	}
	fence := strings.Repeat("`", max(3, longestRun(t.Now)+1))
	return file + ":\n\n" + fence + "\n" + strings.Join(lines, "\n") + rest + "\n" + fence
}

// conversation returns what was said. Of a thread that an agent was given before, it says who
// said what, because another agent may read it.
func (t Placed) conversation() string {
	if len(t.Said) == 1 {
		return t.Said[0].Text
	}
	said := make([]string, 0, len(t.Said))
	for _, c := range t.Said {
		who := "Person"
		if c.Agent {
			who = "Agent"
		}
		if c.Text != "" {
			said = append(said, who+": "+c.Text)
		}
	}
	return strings.Join(said, "\n\n")
}

var backticks = regexp.MustCompile("`+")

func longestRun(s string) int {
	longest := 0
	for _, run := range backticks.FindAllString(s, -1) {
		longest = max(longest, len(run))
	}
	return longest
}

// code marks a text as code, whatever backticks it has.
func code(s string) string {
	longest := longestRun(s)
	if longest == 0 {
		return "`" + s + "`"
	}
	fence := strings.Repeat("`", longest+1)
	return fence + " " + s + " " + fence
}

// HowToAnswer tells an agent in which form it answers the comments that it was given. People
// do not see it.
const HowToAnswer = `When you are done, answer each comment on its own. At the very end of your last answer, write for each of them a line with its number and below it what you did about it, or why you did nothing, in one or two sentences:

--- comment 1
<what you did about comment 1>

The person reads this beside the lines that the comment is about, so leave it out of the rest of your answer.`

// HowToAnswerInTask is the same for an agent whose work the person gets later.
const HowToAnswerInTask = HowToAnswer + `

Those lines stay as they are in the person's files until your work is merged. So write what you changed, as in "Changed it to …", and not what a line says now.`

var (
	answerMark = regexp.MustCompile(`(?i)^\s*--- comment (\d+)\s*:?\s*$`)
	otherMark  = regexp.MustCompile(`^\s*--- \w`)
)

// ByThread returns what an agent has said about each thread that it was asked about, for
// [Folder.Answer]. Those that it does not mention are without a word.
func ByThread(asked []Asked, answers map[int]string) map[string]string {
	said := map[string]string{}
	for _, a := range asked {
		if text := answers[a.No]; text != "" || said[a.Thread] == "" {
			said[a.Thread] = text
		}
	}
	return said
}

// TakeAnswers takes what an agent says about the threads that it was asked about out of its last
// answer, for [Folder.Answer]. It leaves a text without any of them as it is.
func TakeAnswers(text string, asked []Asked) (rest string, said map[string]string) {
	rest, answers := Answers(text)
	known := slices.DeleteFunc(slices.Clone(asked), func(a Asked) bool { return answers[a.No] == "" })
	if len(known) == 0 {
		return text, nil
	}
	return cmp.Or(rest, "The comments are answered."), ByThread(known, answers)
}

// Answers parts the last answer of an agent from what it says about each comment.
func Answers(text string) (rest string, answers map[int]string) {
	answers = map[int]string{}
	no := 0
	var kept strings.Builder
	for line := range strings.Lines(text) {
		if m := answerMark.FindStringSubmatch(line); m != nil {
			no, _ = strconv.Atoi(m[1]) // one that is too large is the number of no comment
			continue
		}
		if otherMark.MatchString(line) {
			no = 0 // a message to another task begins
		}
		if no == 0 {
			kept.WriteString(line)
		} else {
			answers[no] += line
		}
	}
	for no, said := range answers {
		answers[no] = speccomment.Shorten(strings.TrimSpace(said))
	}
	return strings.TrimSpace(kept.String()), answers
}
