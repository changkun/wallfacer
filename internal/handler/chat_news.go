// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/optional"
	"latere.ai/x/wallfacer/internal/pkg/watcher"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/store"
)

const (
	// newsSettles is how long a task has gone no further before the agent of its chat has a turn
	// about it. Others may end within that time, and the person may have the task go on.
	newsSettles = time.Minute
	// newsUnread is how long an answer to news that nobody has read keeps the next one back.
	newsUnread = time.Hour
	// longestNews is how much of the answer of a task the agent of its chat is told.
	longestNews = 1500
)

// A stand is how a task stands that goes no further by itself.
type stand struct {
	agentsession.TaskNews
	key   string        // names this stop of the task and no other one of it
	why   string        // is empty when it has landed
	after time.Duration // for which it may still end by itself
	// calls is false for what the agent only hears with the next message of the person.
	calls bool
}

// startChatNews has the agents of chats say what became of the tasks that come from them.
func (b *Board) startChatNews(ctx context.Context) {
	b.startWatcher(ctx, "chat-news", watcher.Config{
		Wake: b.store, Interval: constants.ChatNewsInterval, SettleDelay: constants.WatcherSettleDelay,
		Init: b.tellChats, Action: b.tellChats,
	})
}

// tellChats begins a turn in the first chat that has news. The agent answers in one chat at a
// time, so the others have theirs after it.
func (b *Board) tellChats(ctx context.Context) {
	chats := b.agentSession.Sessions()
	if chats == nil || !b.may(rules.Start) {
		return
	}
	now := time.Now()
	since := map[string]time.Time{}
	for _, chat := range chats.List(false) {
		tasks := b.tasksOfChat(ctx, chat.ID)
		if len(tasks) == 0 {
			continue
		}
		session, hears := b.hearsNews(ctx, chats, chat, now)
		if !hears {
			continue
		}
		if news := b.newsOf(ctx, tasks, session.Heard.Tasks, since, now); len(news) > 0 && b.beginNews(ctx, chats, chat.ID, session, news) {
			break
		}
	}
	b.newsSince = since
}

// hearsNews reports whether a chat may have a turn that nobody has asked for, whatever became of
// its tasks, and returns what its agent knows.
func (b *Board) hearsNews(ctx context.Context, chats *agentsession.Manager, chat agentsession.SessionMeta, now time.Time) (agentsession.ResumeInfo, bool) {
	conversation, err := chats.Store(chat.ID)
	var session agentsession.ResumeInfo
	if err == nil {
		session, err = conversation.LoadSession()
	}
	if err != nil {
		slog.Warn("chat: the agent does not hear of its tasks", "thread", chat.ID, "err", err)
		return session, false
	}
	most := b.record().TurnsAlone()
	switch heard := session.Heard; {
	case heard == nil, session.FocusedTask != "", len(chats.Waiting(chat.ID)) > 0:
		return session, false
	case most > 0 && heard.Alone >= most, heard.Alone > 0 && chat.Unread && now.Sub(chat.Updated) < newsUnread:
		return session, false
	}
	return session, b.checkProject(b.projectOfChat(ctx, chat.ID)) == nil
}

// newsOf returns the tasks whose stand the agent of their chat does not know, if one of them
// calls for a turn. since has for each stand when it was seen first.
func (b *Board) newsOf(ctx context.Context, tasks []store.Task, heard map[string]string, since map[string]time.Time, now time.Time) (news []stand) {
	calls := false
	for _, s := range b.standsOf(ctx, tasks) {
		if heard[s.Task] == s.key {
			continue
		}
		news = append(news, s)
		name := s.Task + " " + s.key
		at, known := b.newsSince[name]
		if !known {
			at = now
		}
		since[name] = at
		calls = calls || s.calls && now.Sub(at) >= max(newsSettles, s.after)
	}
	if !calls {
		return nil
	}
	return news
}

// standsOf returns how those tasks of a chat stand that go no further by themselves. What has
// landed calls the agent only when none of the others is still to come.
func (b *Board) standsOf(ctx context.Context, tasks []store.Task) (all []stand) {
	open := false
	for i := range tasks {
		t := &tasks[i]
		if t.Archived {
			continue
		}
		s := stand{Task: t.ID.String(), Title: t.Title}
		switch t.Status {
		case store.TaskStatusDone:
			s.State = agentsession.NewsLanded
		case store.TaskStatusWaiting, store.TaskStatusFailed:
			stop := b.whyItNeedsPerson(ctx, t)
			open = open || t.Status == store.TaskStatusWaiting || stop.why == ""
			if stop.why == "" {
				continue
			}
			s.State, s.why, s.after = agentsession.NewsWaits, stop.said(), stop.after
			if t.Status == store.TaskStatusFailed {
				s.State = agentsession.NewsFailed
			}
		case store.TaskStatusBacklog:
			open = open || b.startsByItself(t)
			continue
		case store.TaskStatusCancelled:
			continue
		default:
			open = true
			continue
		}
		s.key = fmt.Sprintf("%s/%d", s.State, t.Turns)
		if t.Landing != nil && t.Landing.Stop != nil {
			s.key += "/" + string(t.Landing.Stop.Problem)
		}
		all = append(all, s)
	}
	for i := range all {
		s := &all[i]
		s.calls = s.State == agentsession.NewsLanded && !open || s.State != agentsession.NewsLanded && !b.isAtTask(ctx, s.Task)
	}
	return all
}

// isAtTask reports whether the last word that a task was given is one that its person has written
// to it: they follow it there, and not in its chat.
func (b *Board) isAtTask(ctx context.Context, task string) bool {
	events, err := b.store.GetEvents(ctx, uuid.MustParse(task))
	if err != nil {
		slog.Warn("chat: nobody knows who wrote to a task last", "task", task, "err", err)
	}
	for _, event := range slices.Backward(events) {
		if event.EventType != store.EventTypeMessage {
			continue
		}
		var last store.Message
		err := json.Unmarshal(event.Data, &last, jsonopt.Read)
		return err == nil && last.From.Kind == store.FromPerson && last.From.Chat == ""
	}
	return false
}

// beginNews has the agent of a chat say what the news means. It reports false when the chat cannot
// be answered in now, and true also while the agent is busy with another message.
func (b *Board) beginNews(ctx context.Context, chats *agentsession.Manager, chat string, session agentsession.ResumeInfo, news []stand) bool {
	b.agentSession.Start()
	turn, free := b.agentSession.BeginNews(chat)
	if !free {
		return true
	}
	message := agentsession.NewOutgoing(chat, b.askAboutNews(ctx, news))
	message.Choice = session.Choice
	for _, s := range news {
		message.News = append(message.News, s.TaskNews)
	}
	if refused := b.startTurn(stampEventActor(ctx), chats, turn, message); refused != nil {
		slog.Warn("chat: the agent does not say what became of its tasks", "thread", chat, "reason", refused.failure.Code(), "err", refused.cause)
		return false
	}
	return true
}

// askAboutNews is what the agent is asked when nobody has written.
func (b *Board) askAboutNews(ctx context.Context, news []stand) string {
	var said strings.Builder
	said.WriteString("Nobody has written. This became of tasks that come from this chat:\n")
	for _, s := range news {
		fmt.Fprintf(&said, "\n- %s “%s” ", s.Task[:8], s.Title)
		if s.State == agentsession.NewsLanded {
			said.WriteString("has landed.\n")
			continue
		}
		fmt.Fprintf(&said, "goes no further: %s.\n", s.why)
		if t, there := b.store.FindTask(ctx, uuid.MustParse(s.Task)); there && optional.Value(t.Result) != "" {
			fmt.Fprintf(&said, "  Its agent wrote:\n\n%s\n", quoted(sanitize.Truncate(*t.Result, longestNews)))
		}
	}
	said.WriteString("\nTell the person, in the language that they use in this chat and in at most four sentences, what they have to know or to decide now, and what you recommend. " +
		"The names of these tasks and how they stand are above your answer, so do not repeat them. Read what you need for that, and change no file. " +
		"When a task asks something that is answered by what the person has said here, you can write the answer as a `message` in a block `board`.")
	return said.String()
}

// quoted marks each line of a text as the words of somebody else.
func quoted(text string) string {
	return "  > " + strings.ReplaceAll(strings.TrimSpace(text), "\n", "\n  > ")
}

// heardNow returns how the tasks of a chat stand, for what its agent knows after a turn.
func (b *Board) heardNow(ctx context.Context, chat string) map[string]string {
	heard := map[string]string{}
	for _, s := range b.standsOf(ctx, b.tasksOfChat(ctx, chat)) {
		heard[s.Task] = s.key
	}
	return heard
}

// hear keeps what the agent of a chat knows after a turn, which began when its tasks stood like
// this. A message of the person ends the count of turns without them.
func (t agentTurn) hear() {
	info, err := t.conversation.LoadSession()
	if err == nil {
		now := agentsession.Heard{Tasks: t.stands}
		if t.isNews() && info.Heard != nil {
			now.Alone = info.Heard.Alone + 1
		}
		info.Heard, info.Choice = &now, t.sent.Choice
		err = t.conversation.SaveSession(info)
	}
	if err != nil {
		slog.Warn("chat: the agent will hear again what became of its tasks", "thread", t.threadID, "err", err)
	}
}

// isNews reports whether nobody has asked for the turn.
func (t agentTurn) isNews() bool { return len(t.sent.News) > 0 }

// prepareNews builds what the agent is asked, and shows above the answer what it is about. When the
// last answer was withdrawn that stands there already.
func (b *Board) prepareNews(ctx context.Context, t *agentTurn) *refusal {
	session, err := t.conversation.LoadSession()
	t.steps = session.Steps
	if _, refused := b.buildPrompt(ctx, t); refused != nil {
		return refused
	}
	var all []agentsession.Message
	if err == nil {
		all, err = t.conversation.Messages()
	}
	if err == nil && (len(all) == 0 || !slices.Equal(all[len(all)-1].News, t.sent.News)) {
		err = t.conversation.AppendMessage(agentsession.NoteOfNews(t.sent.News))
	}
	if err != nil {
		return &refusal{failure: failChatNotSaved, cause: err}
	}
	return nil
}

// isNewsForChat reports whether the agent of its chat may still have to hear that a task has
// ended. The board stays open for that, although nothing goes on in it any more.
func isNewsForChat(t *store.Task) bool {
	ended := t.Status == store.TaskStatusDone || t.Status == store.TaskStatusFailed
	return ended && t.FromChat != nil && time.Since(t.UpdatedAt) < 5*newsSettles
}
