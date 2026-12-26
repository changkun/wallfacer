// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping

import (
	"fmt"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/store"
)

const maxPullTitle = 72 // characters

// PullText returns the title and the text of a pull request for the work of a
// task: its commit message and what was tested. check is the command that has
// passed on the work, or empty, and closing the line about the issue that the work
// resolves, or empty, see [Closing]. No agent writes it, and the person can change it
// on the host.
func PullText(task *store.Task, check, closing string) (title, text string) {
	title, text, _ = strings.Cut(strings.TrimSpace(task.CommitMessage), "\n")
	if title == "" {
		title = task.Label()
		if long := []rune(title); len(long) > maxPullTitle { // it can be the whole prompt
			title = string(long[:maxPullTitle])
		}
	}
	var tested []string
	if check != "" {
		tested = append(tested, fmt.Sprintf("`%s` passes.", check))
	}
	if task.LastTestResult == "pass" {
		tested = append(tested, "An agent has tested what the task asks for.")
	}
	parts := []string{strings.TrimSpace(text), strings.Join(tested, " "), closing}
	return title, strings.Join(slices.DeleteFunc(parts, func(s string) bool { return s == "" }), "\n\n")
}
