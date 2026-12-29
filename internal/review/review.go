// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package review has other agents judge the work on a task.
//
// A [Judge] is a method: one function from the work to a [Verdict]. What starts a review, what
// follows from its verdict, how that is stored and how it is shown is the same for all methods
// and is not decided here.
package review

import (
	"context"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/hooks"
)

// Work is what a review is about.
type Work struct {
	Task         string   // what was asked for
	Criteria     string   // what its person wrote below it
	Requirements []string // each thing that has to be true
	Report       string   // of the agent that did the work
	Evidence     string   // the file with what this agent shows
	Dir          string   // the folder in which the agents of the task start
	Changes      string   // how the change is seen there
	// Patch returns the change itself, for a method whose reviewers do not look for it.
	Patch func(context.Context) (string, error)
}

// Agents are those that a method asks.
type Agents interface {
	// Seats is how many reviewers there are.
	Seats() int
	// Review asks a reviewer once. It remembers nothing of the time before, and it looks at the
	// work where that is without changing it. The error is a sentence.
	Review(ctx context.Context, seat int, prompt string) (Answer, error)
	// Defend asks the agent that did the work. It answers in a copy of its conversation where
	// that is possible, and otherwise knows nothing of the work.
	Defend(ctx context.Context, prompt func(knows bool) string) (Answer, error)
}

// Answer is what an agent has said.
type Answer struct {
	Text  string
	Model string // that it ran on
	Usage harness.Usage
}

// A Judge has agents review work as the hook sets it. The error is that nothing is known about the
// work, for a reason that is none of a reviewer.
type Judge func(ctx context.Context, set hooks.Hook, work Work, by Agents) (Verdict, error)

// Verdict is what a review has come to.
//
//ts:export WorkVerdict
type Verdict struct {
	Outcome hooks.Outcome `json:"outcome"`
	Votes   []Vote        `json:"votes"` // one for each reviewer
}

// Vote is what one reviewer has found.
//
//ts:export ReviewVote
type Vote struct {
	Model string `json:"model,omitempty"`
	// Outcome is that the work passes or fails, or that it is not possible to say, because the
	// reviewer gave no answer.
	Outcome hooks.Outcome `json:"outcome"`
	// Says is why, for a vote that has nothing else to show for it.
	Says         string        `json:"says,omitempty"`
	Requirements []Requirement `json:"requirements,omitempty"`
	Faults       []Fault       `json:"faults,omitempty"`
}

// Requirement is whether one is met.
//
//ts:export ReviewedRequirement
type Requirement struct {
	Says string `json:"says"`
	Met  bool   `json:"met"`
	Why  string `json:"why,omitempty"` // it is not met
}

// Fault is something that a reviewer has against the work, in one sentence.
//
//ts:export ReviewFault
type Fault struct {
	File string `json:"file,omitempty"` // from the folder in which the agents of the task start
	Line int    `json:"line,omitzero"`
	Says string `json:"says"`
	// Shown is how the fault is seen, for the agent that puts it right.
	Shown string `json:"-"`
	// Answer is what the agent that did the work has said to it.
	Answer string `json:"answer,omitempty"`
	State  State  `json:"state,omitempty"`
}

// State is what came of a fault that was talked about.
//
//ts:export ReviewFaultState
type State string

// The states of a fault. Without one nobody has answered it.
const (
	Agreed    State = "agreed"    // the agent that did the work sees it too
	Disputed  State = "disputed"  // it does not, and the reviewer insists
	Withdrawn State = "withdrawn" // the reviewer has taken it back
)

// Stands reports whether the fault is still held against the work.
func (f Fault) Stands() bool { return f.State != Withdrawn }

// decide returns what votes come to when needed of them have to pass the work. A reviewer without
// an answer never counts as one who passes it.
func decide(votes []Vote, needed int) hooks.Outcome {
	passed, silent := 0, 0
	for _, v := range votes {
		switch v.Outcome {
		case hooks.Passed:
			passed++
		case hooks.Failed:
		default:
			silent++
		}
	}
	switch {
	case passed >= needed:
		return hooks.Passed
	case passed+silent >= needed:
		return hooks.Impossible // it hangs on those who gave no answer
	}
	return hooks.Failed
}
