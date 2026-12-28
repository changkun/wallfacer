// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agents

import "slices"

// helpers do something for every task at its own time: when it is made, when it waits and when
// it is committed. They work on what the server knows then, so they are no steps of a flow.
var helpers = []string{Title.Slug, Oversight.Slug, CommitMessage.Slug}

// IsHelper reports whether every task gets the work of an agent anyway.
func IsHelper(slug string) bool { return slices.Contains(helpers, slug) }

// BuiltinAgents is the ordered catalog of built-in sub-agent roles.
// The order determines Agents-tab rendering and registry iteration.
var BuiltinAgents = []Role{
	Title,
	Oversight,
	CommitMessage,
	Implementation,
	Testing,
}
