// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package flow

// Flow says which agents work on a task, and how they share the work. In the console it is
// called a workflow.
type Flow struct {
	// Slug names the flow in addresses, in tasks and in files. It is unique in a registry.
	Slug string

	// Name and Description are what a person reads.
	Name, Description string

	// Steps are done in their order, see [Execute].
	Steps []Step

	// Builtin is true for a flow that comes with the program.
	Builtin bool

	// Dynamic has the agents share out the work themselves: the first one gets the task, and
	// the others what an agent hands to them.
	Dynamic bool

	// Topology says who may hand on work in a dynamic flow. Empty is
	// [TopologyOrchestratorWorker].
	Topology Topology

	// MaxHandoffDepth is how deep work may be handed on with [TopologyMesh]. Zero is 3.
	MaxHandoffDepth int
}

// Topology says which agents of a dynamic flow may hand on work.
type Topology string

const (
	// TopologyOrchestratorWorker lets only the first agent hand on work.
	TopologyOrchestratorWorker Topology = "orchestrator-worker"

	// TopologyMesh lets every agent hand on what it gets.
	TopologyMesh Topology = "mesh"
)

// Step is what one agent does in a flow.
type Step struct {
	// AgentSlug is the short name of the agent, see agents.Role. An agent has one step in a
	// flow, because its answer is found by its name.
	AgentSlug string

	// Optional lets the run go on when the step fails.
	Optional bool

	// InputFrom is the step before this one whose answer it gets. Empty: those of all.
	InputFrom string

	// TaskOnly leaves out the answers of the steps before it. InputFrom has no meaning then.
	TaskOnly bool

	// RunInParallelWith are steps that are done at the same time. It is enough that one of two
	// names the other.
	RunInParallelWith []string

	// BackTo has the step judge the work. When it does not pass, the run goes back to this
	// earlier step, and all steps from there are done again.
	BackTo string

	// AtMost is how often the step sends the work back. Zero is 3.
	AtMost int
}

// MostRounds is the largest AtMost.
const MostRounds = 10
