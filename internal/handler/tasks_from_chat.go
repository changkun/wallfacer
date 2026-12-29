// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
	"latere.ai/x/wallfacer/internal/workcopy"
)

var failTaskFromChat = newFailure(http.StatusBadRequest, "task_chat_invalid",
	"The chat that proposed this task no longer exists. Reload the page.")

// longestProposal limits the name of a proposal, which stands for a text and is short.
const longestProposal = 100

// checkFromChat refuses a task from a chat that the person does not see.
func (b *Board) checkFromChat(r *http.Request, from *store.ChatOrigin) *refusal {
	if from == nil {
		return nil
	}
	chats := b.agentSession.Sessions()
	if chats == nil || from.Proposal == "" || len(from.Proposal) > longestProposal || b.chatHidden(r, from.Chat) {
		return &refusal{failure: failTaskFromChat}
	}
	if _, err := chats.Meta(from.Chat); err != nil {
		return &refusal{failure: failTaskFromChat, cause: err}
	}
	return nil
}

// createOnce creates a task, unless a proposal of a chat is one already. created is false
// for the task that was there.
func (b *Board) createOnce(ctx context.Context, then work.Then, opts store.TaskCreateOptions) (task *store.Task, created bool, err error) {
	if opts.FromChat != nil {
		b.proposed.Lock()
		defer b.proposed.Unlock()
		for _, there := range b.tasksOfChat(ctx, opts.FromChat.Chat) {
			if *there.FromChat == *opts.FromChat {
				return &there, false, nil
			}
		}
	}
	task, err = b.createOne(ctx, store.TriggerUser, then, opts)
	return task, err == nil, err
}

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
				fmt.Fprintf(&said, ", landed in %s as %s", folder, where[folder])
			} else if dir := where[folder]; workcopy.At(dir) == dir {
				fmt.Fprintf(&said, ", works in %s", dir)
			}
		}
	}
	return said.String()
}
