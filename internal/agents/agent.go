// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agents

import (
	"slices"

	"latere.ai/x/wallfacer/internal/pkg/yamldir"
)

// Role is a descriptor for one sub-agent role: what it is, what it
// reads from, and what prompt template it renders. The runner owns
// the dispatch plumbing (mount profile, parse function, sandbox
// routing) via its own binding table keyed by Role.Slug. Consumers
// who render agents (the Agents tab, the Flow composer) see only
// these neutral descriptor fields.
type Role struct {
	// Slug is the kebab-case identifier. Every reference to an
	// agent from other packages (Flow steps, API URLs, log labels)
	// is by slug. Required and unique within a registry.
	Slug string

	// Title is the human-readable name shown in UI.
	Title string

	// Description is the one-line summary the Agents tab renders.
	Description string

	// Icon is the name of the icon that stands for the agent in the
	// console, such as "bug". Empty, and a name that the console does
	// not know, mean the first letter of the title.
	Icon string

	// PromptTemplateName names the prompts-package API template
	// this agent renders (e.g. "title", "refinement"). Empty when
	// the agent consumes a prompt handed to it by the caller
	// without a built-in template (implementation, testing).
	PromptTemplateName string

	// Capabilities is a declarative list of what the agent needs
	// from its execution environment. Values are stable strings
	// ("workspace.read", "workspace.write", "board.context"); the
	// runner decides by them which folders the agent is given, and
	// the Flow UI surfaces them to the user.
	Capabilities []string

	// Multiturn is advisory metadata: true when the agent
	// participates in a multi-turn session loop. UI consumers use
	// it to label the row; the runner's binding table is the
	// source of truth for dispatch.
	Multiturn bool

	// Model is the choice of what this agent always runs on, as
	// harness.AccountOf reads it, whatever the task and the
	// settings say. Empty, as in the built-in roles: that of the
	// task, else that of the settings (envconfig.Config.ChoiceFor).
	Model string

	// Harness is the ID of a harness that this agent always runs
	// on, such as "codex". Only a file can name one; the console
	// offers models. Model is then the name that this harness has.
	Harness string

	// PromptTmpl is the inline system prompt body for a user-
	// authored agent. When non-empty, the runner uses this verbatim
	// (after executing any template substitutions) in place of
	// looking up PromptTemplateName from the embedded prompts
	// catalog. Built-in roles leave this empty and rely on the
	// prompts package; user-authored clones that want a custom
	// system prompt populate it from the Agents-tab editor.
	PromptTmpl string
}

// Capability values referenced from built-in descriptors. API
// responses surface the raw strings.
const (
	CapWorkspaceRead  = "workspace.read"
	CapWorkspaceWrite = "workspace.write"
	CapBoardContext   = "board.context"
)

// Registry is the merged catalog of built-in and user-authored agents.
type Registry struct {
	order []string
	byKey map[string]Role

	problems []yamldir.Problem
}

// Problems returns the files in the user's directory that define no agent.
func (r *Registry) Problems() []yamldir.Problem { return slices.Clone(r.problems) }

// NewBuiltinRegistry returns the registry populated with the five
// built-in agent roles in registration order.
func NewBuiltinRegistry() *Registry {
	return NewRegistry(BuiltinAgents...)
}

// NewRegistry returns a Registry populated with the given roles in
// declaration order.
func NewRegistry(roles ...Role) *Registry {
	reg := &Registry{byKey: make(map[string]Role, len(roles))}
	for _, a := range roles {
		reg.order = append(reg.order, a.Slug)
		reg.byKey[a.Slug] = a
	}
	return reg
}

// Get returns the Role with the given slug and whether it was found.
func (r *Registry) Get(slug string) (Role, bool) {
	role, ok := r.byKey[slug]
	return role, ok
}

// List returns the registry's roles in registration order.
func (r *Registry) List() []Role {
	out := make([]Role, 0, len(r.order))
	for _, slug := range r.order {
		out = append(out, r.byKey[slug])
	}
	return out
}
