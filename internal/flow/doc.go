// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package flow defines the Flow primitive: an ordered composition of
// sub-agent roles from internal/agents. A Flow is a user-facing
// declaration (pick a sequence of agents, declare which can run in
// parallel, mark which are optional).
//
// The package owns the data model, the built-in catalog merged with the user's
// files, and the order in which steps run. [Execute] walks a flow and leaves
// the work of a step to its [Crew], which internal/runner implements.
package flow
