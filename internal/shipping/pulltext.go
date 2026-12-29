// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping

import (
	"fmt"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/record"
	"latere.ai/x/wallfacer/internal/store"
)

const longestTitle = 72 // characters

// TitleOf returns what a task is called in git and on the host.
func TitleOf(task *store.Task) string {
	title := task.Label()
	if long := []rune(title); len(long) > longestTitle { // a person can have given a longer one
		title = string(long[:longestTitle])
	}
	return title
}

// PullText returns the title and the text of a pull request for the work of a
// task: its commit message and what was tested. commands are those that have
// passed on the work, and closing the line about the issue that the work
// resolves, or empty, see [Closing]. kept is the record of the work, or empty: a host
// that makes one commit of all can leave out what is in theirs. No agent writes it, and
// the person can change it on the host.
func PullText(task *store.Task, commands []string, closing, kept string) (title, text string) {
	title, text, _ = strings.Cut(strings.TrimSpace(record.Without(task.CommitMessage)), "\n")
	if title == "" {
		title = TitleOf(task)
	}
	var tested []string
	for _, command := range commands {
		tested = append(tested, fmt.Sprintf("`%s` passes.", command))
	}
	if last, ran := task.Reviewed(); ran && last.Outcome == hooks.Passed {
		tested = append(tested, "Agents have reviewed the change.")
	}
	parts := []string{strings.TrimSpace(text), strings.Join(tested, " "), closing, kept}
	return title, strings.Join(slices.DeleteFunc(parts, func(s string) bool { return s == "" }), "\n\n")
}
