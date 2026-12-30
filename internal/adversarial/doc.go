// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package adversarial has reviewers and the agent that did the work debate about it: [Debate] is a
// method of review, see package review.
//
// A reviewer names faults, the author agrees with each or rebuts it, and the reviewer then keeps or
// withdraws it. All of it is kept in memory, and what is left at the end is the vote of the
// reviewer. What the agents are told is in prompts.go, and how their answers are read in form.go.
package adversarial

import "runtime"

// Supported is whether debates run on this system. The engine syncs the folders that it writes,
// which Windows refuses.
const Supported = runtime.GOOS != "windows"
