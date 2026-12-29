// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agents

// Implementation runs each turn of the task-execution loop with
// read-write access to the task's worktree + board context.
var Implementation = Role{
	Slug:         "impl",
	Title:        "Implementation",
	Description:  "Does the work that the task asks for, in the working copy of the task.",
	Icon:         "code",
	Capabilities: []string{CapWorkspaceWrite, CapBoardContext},
	Multiturn:    true,
}

// Testing runs the task's test suite after Implementation and
// classifies the verdict.
var Testing = Role{
	Slug:         "test",
	Title:        "Testing",
	Description:  "Checks the result of a task and says whether it passes.",
	Icon:         "test",
	Capabilities: []string{CapWorkspaceWrite, CapBoardContext},
	Multiturn:    true,
}
