// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import "strings"

// The lines around a new task prompt in the reply of an agent.
const (
	taskPromptOpen  = "<task-prompt>"
	taskPromptClose = "</task-prompt>"
)

// TaskPromptRules tells the agent in a chat about a task how it changes the
// prompt of the task. It is part of every such request, whatever the user made
// of the prompt template, because SplitTaskPrompt depends on it.
const TaskPromptRules = `How to change the prompt of the task:
- Write the complete new prompt between a line that holds only ` + taskPromptOpen + ` and a line that holds only ` + taskPromptClose + `. What stands between them replaces the whole prompt.
- Everything else you write is an answer to the user and is not stored in the task.
- Leave both lines out when you answer a question, ask one back, or were not asked for a change. The prompt then stays as it is.`

// SplitTaskPrompt separates the new task prompt in a reply from what the user
// reads. The text is the reply without the marks around the prompt. The prompt
// is empty when the reply gives none.
func SplitTaskPrompt(reply string) (text, prompt string) {
	lines := strings.Split(reply, "\n")
	open, end := -1, -1
	for i, line := range lines {
		switch strings.TrimSpace(line) {
		case taskPromptOpen:
			open, end = i, -1
		case taskPromptClose:
			if open >= 0 && end < 0 {
				end = i
			}
		}
	}
	if end < 0 {
		return reply, ""
	}
	prompt = strings.TrimSpace(strings.Join(lines[open+1:end], "\n"))
	if prompt == "" {
		return reply, ""
	}
	parts := []string{
		strings.TrimSpace(strings.Join(lines[:open], "\n")),
		prompt,
		strings.TrimSpace(strings.Join(lines[end+1:], "\n")),
	}
	return strings.TrimSpace(strings.Join(parts, "\n\n")), prompt
}
