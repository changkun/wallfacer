// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"slices"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/flow"
)

// AgentsRegistry returns the merged built-in + user-authored
// registry. Falls back to a built-in-only registry when the runner
// is not wired (test harnesses).
func (a *App) AgentsRegistry() *agents.Registry {
	if a.Runner != nil {
		if reg := a.Runner.AgentsRegistry(); reg != nil {
			return reg
		}
	}
	return agents.NewBuiltinRegistry()
}

// FlowsWithAgent returns the names of the flows that have a step for the agent.
func (a *App) FlowsWithAgent(slug string) []string {
	var names []string
	for _, f := range a.FlowsRegistry().List() {
		if slices.ContainsFunc(f.Steps, func(s flow.Step) bool { return s.AgentSlug == slug }) {
			names = append(names, f.Name)
		}
	}
	return names
}
