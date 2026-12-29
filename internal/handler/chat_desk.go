// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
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
