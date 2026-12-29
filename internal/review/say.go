// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package review

import (
	"fmt"
	"strings"

	"latere.ai/x/wallfacer/internal/hooks"
)

// String is the vote in sentences, for whoever has no screen for it.
func (v Vote) String() string {
	var said []string
	switch v.Outcome {
	case hooks.Passed:
		said = append(said, "The work passes.")
	case hooks.Failed:
		said = append(said, "The work does not pass.")
	default:
		said = append(said, "There is no answer.")
	}
	if v.Says != "" {
		said = append(said, v.Says)
	}
	for _, r := range v.Requirements {
		if !r.Met {
			said = append(said, strings.TrimSpace(fmt.Sprintf("Not met: %s %s", Sentence(r.Says), r.Why)))
		}
	}
	for _, f := range v.Faults {
		said = append(said, f.String())
	}
	return strings.Join(said, "\n")
}

// String is the fault in one line.
func (f Fault) String() string {
	line := f.Says
	switch {
	case f.File != "" && f.Line > 0:
		line = fmt.Sprintf("%s:%d: %s", f.File, f.Line, f.Says)
	case f.File != "":
		line = f.File + ": " + f.Says
	}
	switch f.State {
	case Withdrawn:
		line += " The reviewer has withdrawn this."
	case Agreed, Disputed:
		line = strings.TrimSpace(line + " Answer: " + f.Answer)
	}
	return line
}

// Against is what those have against the work who have not passed it, for the agent that did it.
// What several name with the same words is said once.
func (v Verdict) Against() string {
	var said []string
	heard := map[string]bool{}
	add := func(point string) {
		if point != "" && !heard[point] {
			heard[point] = true
			said = append(said, "- "+strings.ReplaceAll(point, "\n", "\n  "))
		}
	}
	for _, vote := range v.Votes {
		if vote.Outcome != hooks.Failed {
			continue
		}
		add(vote.Says)
		for _, r := range vote.Requirements {
			if !r.Met {
				add(strings.TrimSpace(fmt.Sprintf("Not met: %s %s", Sentence(r.Says), r.Why)))
			}
		}
		for _, f := range vote.Faults {
			if !f.Stands() {
				continue
			}
			f.State = "" // it knows what it has answered
			point := f.String()
			if f.Shown != "" {
				point += "\n" + f.Shown
			}
			add(point)
		}
	}
	return strings.Join(said, "\n")
}

// Problems counts what the reviewers name that stands against the work: each fault, and each
// requirement that is not met. What several name with the same words counts once.
func (v Verdict) Problems() int {
	named := map[Fault]bool{}
	for _, vote := range v.Votes {
		for _, r := range vote.Requirements {
			if !r.Met {
				named[Fault{Says: r.Says}] = true // whatever each of them gives as the reason
			}
		}
		for _, f := range vote.Faults {
			if f.Stands() {
				named[Fault{File: f.File, Line: f.Line, Says: f.Says}] = true
			}
		}
	}
	return len(named)
}
