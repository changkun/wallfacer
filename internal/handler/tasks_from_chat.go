// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// tasksOfChat returns the tasks that were proposed in a chat and that the person sees, the
// first one first.
func (b *Board) tasksOfChat(ctx context.Context, chat string) []store.Task {
	tasks := slices.DeleteFunc(b.store.TasksForPrincipal(ctx, principalFrom(ctx), true), func(t store.Task) bool {
		return t.FromChat == nil || t.FromChat.Chat != chat
	})
	slices.SortFunc(tasks, func(x, y store.Task) int { return x.CreatedAt.Compare(y.CreatedAt) })
	return tasks
}

// tellOfTasks tells the agent of a chat what became of the tasks that it proposed. It is
// empty when there are none.
func (b *Board) tellOfTasks(ctx context.Context, chat string) string {
	tasks := b.tasksOfChat(ctx, chat)
	if len(tasks) == 0 {
		return ""
	}
	var said strings.Builder
	said.WriteString("The person has made these tasks of what you proposed in this chat. This is how they are now:\n")
	for _, t := range tasks {
		fmt.Fprintf(&said, "\n- %q: %s", t.Title, t.Status)
		// Where its work is, for an agent that is asked about it.
		where := t.CommitHashes
		if len(where) == 0 {
			where = t.WorktreePaths
		}
		for _, folder := range slices.Sorted(maps.Keys(where)) {
			if len(t.CommitHashes) > 0 {
				fmt.Fprintf(&said, ", merged in %s as %s", folder, where[folder])
			} else if dir := where[folder]; workcopy.At(dir) == dir {
				fmt.Fprintf(&said, ", works in %s", dir)
			}
		}
	}
	return said.String()
}
