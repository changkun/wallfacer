// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package flow

import (
	"fmt"
	"slices"
)

// Reason is what is wrong with a flow.
type Reason string

// The reasons for which a flow cannot be used.
const (
	NoName       Reason = "it has no name"
	NoSteps      Reason = "it has no steps"
	NoAgent      Reason = "a step has no agent"
	AgentTwice   Reason = "an agent has two steps"
	BadParallel  Reason = "a step names one beside it that is not in the flow, or itself"
	BadBackTo    Reason = "a step sends work back to one that does not come before it"
	BadRounds    Reason = "a step sends work back less than once or more than 10 times"
	BadTopology  Reason = "it names a topology that there is not"
	BadHandovers Reason = "it has a negative number of handoffs"
)

// Problem is why a flow cannot be used.
type Problem struct {
	Reason Reason
	Step   int    // counted from 1; 0 when it is about the whole flow
	Name   string // the agent or the topology that is wrong
}

func (p *Problem) Error() string {
	text := string(p.Reason)
	if p.Step > 0 {
		text = fmt.Sprintf("step %d: %s", p.Step, text)
	}
	if p.Name != "" {
		text += fmt.Sprintf(" (%q)", p.Name)
	}
	return text
}

// Check returns what is wrong with a flow, or nil. Whether its agents exist is not looked at,
// because they come and go without it.
func (f Flow) Check() *Problem {
	switch {
	case f.Name == "":
		return &Problem{Reason: NoName}
	case len(f.Steps) == 0:
		return &Problem{Reason: NoSteps}
	case f.MaxHandoffDepth < 0:
		return &Problem{Reason: BadHandovers}
	case !slices.Contains([]Topology{"", TopologyOrchestratorWorker, TopologyMesh}, f.Topology):
		return &Problem{Reason: BadTopology, Name: string(f.Topology)}
	}
	has := map[string]bool{}
	for i, s := range f.Steps {
		switch {
		case s.AgentSlug == "":
			return &Problem{Reason: NoAgent, Step: i + 1}
		case has[s.AgentSlug]:
			return &Problem{Reason: AgentTwice, Step: i + 1, Name: s.AgentSlug}
		}
		has[s.AgentSlug] = true
	}
	all := stages(f.Steps)
	for i, s := range f.Steps {
		for _, beside := range s.RunInParallelWith {
			if beside == s.AgentSlug || !has[beside] {
				return &Problem{Reason: BadParallel, Step: i + 1, Name: beside}
			}
		}
		if s.BackTo == "" {
			continue
		}
		if back := stageOf(all, s.BackTo); back < 0 || back >= stageOf(all, s.AgentSlug) {
			return &Problem{Reason: BadBackTo, Step: i + 1, Name: s.BackTo}
		}
		if s.AtMost < 0 || s.AtMost > MostRounds {
			return &Problem{Reason: BadRounds, Step: i + 1, Name: s.AgentSlug}
		}
	}
	return nil
}
