// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agents

// Implementation runs each turn of the task-execution loop with
// read-write access to the task's worktree + board context.
var Implementation = Role{
	Slug:         "impl",
	Title:        "Implementation",
	Description:  "Works on the task in its working copy.",
	Icon:         "code",
	Capabilities: []string{CapWorkspaceWrite, CapBoardContext},
	Multiturn:    true,
}

// Testing runs the task's test suite after Implementation and
// classifies the verdict.
var Testing = Role{
	Slug:         "test",
	Title:        "Testing",
	Description:  "Tests the result of a task: passed or failed.",
	Icon:         "test",
	Capabilities: []string{CapWorkspaceWrite, CapBoardContext},
	Multiturn:    true,
}
