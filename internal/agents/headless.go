// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agents

// Title is the descriptor for the title-generation sub-agent.
// Produces a 2–5 word summary of a task's prompt; no workspace access.
var Title = Role{
	Slug:               "title",
	Title:              "Title",
	Description:        "Names a task in two to five words.",
	PromptTemplateName: "title",
}

// Oversight is the descriptor for the oversight-summary sub-agent.
// Parses the post-run event timeline into a structured phase list.
var Oversight = Role{
	Slug:               "oversight",
	Title:              "Oversight",
	Description:        "Sums up what an agent did, as a list of its phases.",
	PromptTemplateName: "oversight",
}

// CommitMessage is the descriptor for the commit-message generation
// sub-agent.
var CommitMessage = Role{
	Slug:               "commit-msg",
	Title:              "Commit message",
	Description:        "Writes the commit message from the task and its changes.",
	PromptTemplateName: "commit_message",
}
