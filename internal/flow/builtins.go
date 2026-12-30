// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package flow

import (
	"strings"

	"latere.ai/x/wallfacer/internal/agents"
)

// Usual is the flow of a task that names none.
const Usual = "implement"

// builtins are the flows that come with the program. NewBuiltinRegistry marks them as such.
var builtins = []Flow{
	{
		Slug: Usual, Name: "Implement",
		Description: "One agent makes the change",
		Steps:       []Step{{AgentSlug: agents.Implementation.Slug}},
	},
	{
		Slug: "implement-in-parts", Name: "Implement in parts",
		Description: "A large task is split, and several agents work at the same time",
		Steps:       []Step{{AgentSlug: agents.Implementation.Slug}},
		Dynamic:     true,
	},
}

// ofAgent begins the name of the flow in which one agent works alone.
const ofAgent = "agent/"

// Of returns the flow in which one agent works alone.
func Of(agent string) string { return ofAgent + agent }

// AgentOf returns the agent of a flow in which one agent works alone, such as agent/review. No
// file can define such a flow, because a short name has no slash.
func AgentOf(slug string) (agent string, alone bool) {
	agent, alone = strings.CutPrefix(slug, ofAgent)
	return agent, alone && agent != ""
}
