// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"latere.ai/x/wallfacer/internal/agentsession"
)

// A chatDesk is how the agent of a chat takes part in the work on the board, for one answer.
type chatDesk struct {
	b    *Board
	chat string
	of   *agentsession.ConversationStore
	news agentsession.News // what became of its changes, as far as it does not know that
}

func (b *Board) deskOf(chat string, of *agentsession.ConversationStore) chatDesk {
	d := chatDesk{b: b, chat: chat, of: of}
	var err error
	if d.news, err = of.News(); err != nil {
		slog.Warn("chat: the agent is not told what became of its changes", "thread", chat, "err", err)
	}
	return d
}

// writeBoard writes the tasks of the project as they are now where the agent reads them.
func (d chatDesk) writeBoard(ctx context.Context) {
	board, err := d.b.runner.BoardForChat(ctx, d.b.key, d.b.projectOfChat(ctx, d.chat))
	if err == nil {
		err = d.of.WriteBoard(board)
	}
	if err != nil {
		slog.Warn("chat: the agent reads the tasks as they were before", "thread", d.chat, "err", err)
	}
}

// aboutBoard tells the agent where it reads them.
func (d chatDesk) aboutBoard() agentsession.Instruction {
	return agentsession.Instruction{About: "board", Text: fmt.Sprintf("The tasks of this project are in %s: the `short_id` of each, its state, what it waits for and the files that it has changed. "+
		"The file is written anew for each message. Read it before you write about the tasks or change them. Under `other_projects` it has only the names of the open tasks of other projects.", d.of.Board())}
}

// rights is what the agent is told of what becomes of its changes.
func (d chatDesk) rights(ctx context.Context) agentsession.Instruction {
	says := "In this project, the person decides about each change that you write for the board, with a button in its row. Never write that a task exists, has started or has changed because you wrote so."
	if d.b.goesAlone(ctx, d.chat) {
		says = "In this project, the changes that you write for the board are made when your answer ends, and only `cancel` waits for the person. A new task starts at once, or when what it waits for has landed. " +
			"Write only changes that follow from what the person wants. With the next message you are told what became of them."
	}
	return agentsession.Instruction{About: "changes", Text: says}
}

// tellNews is what stands before a message about the changes of earlier answers.
func (d chatDesk) tellNews() string {
	if d.news.Text == "" {
		return ""
	}
	return "What became of the changes that you wrote for the board:\n" + d.news.Text + "\n"
}

// told says that the agent has answered to the news.
func (d chatDesk) told() {
	if err := d.of.Told(d.news); err != nil {
		slog.Warn("chat: the agent is told again what became of its changes", "thread", d.chat, "err", err)
	}
}

// changes reads what an answer asks for. What nobody can do is refused for good, and the agent
// hears why with its next message.
func (d chatDesk) changes(ctx context.Context, answer string, at time.Time) []agentsession.Change {
	all := d.b.changesIn(ctx, d.chat, answer, at)
	refused := slices.DeleteFunc(slices.Clone(all), func(c agentsession.Change) bool { return c.State != agentsession.ChangeRefused })
	if err := d.of.Settle(refused...); err != nil {
		slog.Warn("chat: the agent is not told why its changes were refused", "thread", d.chat, "err", err)
	}
	return all
}
