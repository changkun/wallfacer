// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/store"
)

// sayChanges tells an agent that works in the folders of a task how it sees what the task has
// changed there. It gets the commands and not the changes: these can be long, it needs only
// some of them at a time, and what a prompt has no room for would be overlooked.
func sayChanges(ctx context.Context, code place.Place, task *store.Task) string {
	folders := slices.Sorted(maps.Keys(task.WorktreePaths))
	var said []string
	for _, folder := range folders {
		git := "git"
		if len(folders) > 1 {
			git = fmt.Sprintf("git -C %q", task.WorktreePaths[folder])
		}
		base, err := code.Work(task).Begins(ctx, folder)
		if err != nil {
			logger.Runner.Warn("an agent is not told where the changes of a task begin", "task", task.ID, "folder", folder, "error", err)
			base = "HEAD" // what is not committed can still be shown
		}
		said = append(said, fmt.Sprintf("- `%s diff --stat %s` names the files that have changed, and `%s diff %s -- <file>` shows one of them.\n"+
			"- `%s status --short` also names the new files that are not committed, with ??.", git, base, git, base, git))
	}
	return paragraphs(said...)
}
