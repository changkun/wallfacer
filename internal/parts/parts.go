// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package parts knows the file with which the agent of a task splits its work: that agent is
// the lead, and other agents do the parts. Here a file is read and refused. What becomes of the
// parts is up to the caller, who says what there is already and gets back what is to be there.
package parts

import (
	"slices"
	"strings"

	"latere.ai/x/pkg/sanitize"
)

const (
	// FileName is what the file is called that a lead writes.
	FileName = "plan.json"
	// Mark stands before the plan at the end of an answer. An agent that cannot write into the
	// folder of its task hands it in like this.
	Mark = "--- plan"
	// Most is how many parts one file can have. There can be more in the end.
	Most = 20
	// Small is the only size that a part can be given.
	Small = "small"
	// NameOfLead is to whom a part writes, so no part is called that.
	NameOfLead = "lead"

	// longestWhy is how much of the reason is kept, in characters: it is one line on a screen.
	longestWhy = 300
)

// Part is a piece of the work of a task that another agent does.
type Part struct {
	Name string
	// Do is all that its agent is told.
	Do string
	// Done are its requirements, each in one line.
	Done []string
	// After are the parts whose work it builds on.
	After []string
	// Reads is set when it changes no files. Its answer is the result then.
	Reads bool
	// Size is Small, or empty for the model of the task.
	Size string
	// Review is the method by which its work is reviewed, and empty for a part that reads.
	Review string
	// Agent is the one that does it.
	Agent string
}

// Plan is a file that was taken. It has what changes and not what stays.
type Plan struct {
	Why string
	// Parts are new, or take the place of the one with the same name. They are whole, also
	// where the lead has written only what is new.
	Parts []Part
	// Cancel are the names of parts that are to end.
	Cancel []string
}

// State is how far a part is.
type State int

// The states of a part, as far as they decide what can be changed.
const (
	Queued  State = iota // no agent has begun with it
	Working              // it goes on by itself: an agent works on it, or it is reviewed or merged
	Halted               // it has begun and goes on when the lead says so: blocked, failed or stopped
	Done
	Cancelled
)

// Present is a part that the task has already.
type Present struct {
	Part
	State State
}

// Agent is one that can do a part.
type Agent struct {
	Name  string
	Reads bool // it cannot change files
}

// Lead is what has to be known about the task whose agent hands in a plan.
type Lead struct {
	// IsPart is set for a part, which cannot be split again.
	IsPart bool
	// Alone is set when the task cannot have parts, whatever its agent wants.
	Alone bool
	// Parts are those that the task has, in the order in which they were added.
	Parts []Present
	// Agents are those that can do a part, with the lead itself first. It does what names no other.
	Agents []Agent
	// Methods are the methods of review, with the usual one first.
	Methods []string
	// NotHere are those of them that this computer cannot do, because it runs Windows.
	NotHere []string
}

// Take reads a plan. Either all of it holds or nothing: then mistakes has a sentence for each
// thing that is wrong, for the agent that wrote it.
func Take(content string, lead Lead) (plan Plan, mistakes []string) {
	switch {
	case lead.IsPart:
		return Plan{}, []string{`A part cannot be split. Ask the lead with a message to "` + NameOfLead + `".`}
	case lead.Alone:
		return Plan{}, []string{"This task cannot have parts."}
	}
	is, wrong := read(content)
	if wrong != "" {
		return Plan{}, []string{"The plan could not be read: " + wrong + "."}
	}
	c := newCheck(is, lead)
	c.all()
	if len(c.mistakes) > 0 {
		return Plan{}, c.mistakes
	}
	c.plan.Why = sanitize.Truncate(oneLine(is.Why), longestWhy)
	return c.plan, nil
}

// FromAnswer parts an answer from the plan in it, which ends with the answer or where the next
// mark begins, such as that of a message.
func FromAnswer(answer string) (rest, plan string, found bool) {
	var kept, taken strings.Builder
	to := &kept
	for line := range strings.Lines(answer) {
		bare := strings.TrimSpace(line)
		if strings.EqualFold(bare, Mark) {
			to, found = &taken, true
			continue
		}
		if strings.HasPrefix(bare, "--- ") {
			to = &kept
		}
		to.WriteString(line)
	}
	if !found {
		return answer, "", false
	}
	return strings.TrimSpace(kept.String()), strings.TrimSpace(taken.String()), true
}

func oneLine(text string) string { return strings.Join(strings.Fields(text), " ") }

// each returns the texts in the form that f gives them, without the empty ones and without what
// was there before.
func each(texts []string, f func(string) string) []string {
	var all []string
	for _, text := range texts {
		if text = f(text); text != "" && !slices.Contains(all, text) {
			all = append(all, text)
		}
	}
	return all
}
