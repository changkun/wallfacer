// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failChangeNotFound = failure.New(failure.NotFound, "chat_change_not_found",
		"This change no longer exists. Reload the page.")
	failChangeRefused = failure.New(failure.Conflict, "chat_change_refused",
		"This change is not possible. The chat shows why.")
)

// changesIn reads what an answer of the agent of a chat asks for. It can only mean tasks of the
// project of the chat.
func (b *Board) changesIn(ctx context.Context, chat, answer string, at time.Time) []agentsession.Change {
	changes := agentsession.ReadChanges(answer, at)
	if len(changes) == 0 {
		return nil
	}
	project := b.projectOfChat(ctx, chat)
	its := slices.DeleteFunc(b.Store.ListTasks(ctx, true), func(t store.Task) bool { return t.Project != project })
	for i := range changes {
		nameTasks(&changes[i], its)
	}
	return changes
}

// nameTasks has a change name its tasks by their whole IDs and by their titles, or refuses it.
func nameTasks(c *agentsession.Change, of []store.Task) {
	find := func(id string) (whole, title string) {
		i := slices.IndexFunc(of, func(t store.Task) bool { return strings.HasPrefix(t.ID.String(), id) })
		switch {
		case i < 0:
			c.Refuse(fmt.Sprintf("There is no task %s in this project.", id))
			return id, ""
		case of[i].IsPart():
			c.Refuse(fmt.Sprintf("%s is a part of another task, which decides about it.", id))
		case of[i].IsRoutine():
			c.Refuse(fmt.Sprintf("%s is a routine, which only a person changes.", id))
		}
		return of[i].ID.String(), of[i].Label()
	}
	if c.State != agentsession.ChangeOpen {
		return
	}
	if c.Kind != agentsession.ChangeTask {
		c.Task, c.Title = find(c.Task)
	}
	for i := range c.After {
		if a := &c.After[i]; a.Task != "" {
			a.Task, a.Title = find(a.Task)
		}
	}
}

// ShowChanges gives the messages of a chat what their agent asks for and what became of it.
// Those from before the answers were read are read now.
func (b *Board) ShowChanges(ctx context.Context, chat string, of *agentsession.ConversationStore, messages []agentsession.Message) error {
	for i := range messages {
		if m := &messages[i]; m.Role == "assistant" && len(m.Changes) == 0 {
			m.Changes = b.changesIn(ctx, chat, m.Content, m.Timestamp)
		}
	}
	if err := of.Settled(messages); err != nil {
		return err
	}
	made := b.madeIn(ctx, chat)
	for _, m := range messages {
		for i := range m.Changes {
			showMade(&m.Changes[i], made)
		}
	}
	return nil
}

// madeIn returns the tasks that were made of the changes of a chat, by the ID of the change. One
// that is in the trash is not among them, so its change can be done once more.
func (b *Board) madeIn(ctx context.Context, chat string) map[string]string {
	made := map[string]string{}
	for _, t := range b.TasksOfChat(ctx, chat) {
		if _, is := made[t.FromChat.Proposal]; !is {
			made[t.FromChat.Proposal] = t.ID.String()
		}
	}
	return made
}

func showMade(c *agentsession.Change, made map[string]string) {
	if task := made[c.ID]; c.Kind == agentsession.ChangeTask && task != "" {
		c.State, c.Why, c.Task = agentsession.ChangeDone, "", task
	}
	for i := range c.After {
		if a := &c.After[i]; a.Change != "" {
			a.Task = made[a.Change]
		}
	}
}

// changeOf returns a change of a chat as it is now.
func (b *Board) changeOf(ctx context.Context, chat string, of *agentsession.ConversationStore, id string) (agentsession.Change, *Refusal) {
	messages, err := of.Messages()
	if err == nil {
		err = b.ShowChanges(ctx, chat, of, messages)
	}
	if err != nil {
		return agentsession.Change{}, &Refusal{Failure: FailChatUnreadable, Cause: err}
	}
	for _, m := range slices.Backward(messages) {
		if i := slices.IndexFunc(m.Changes, func(c agentsession.Change) bool { return c.ID == id }); i >= 0 {
			return m.Changes[i], nil
		}
	}
	return agentsession.Change{}, &Refusal{Failure: failChangeNotFound}
}

// ChatChangeDone is a change that a person has had done, and its task as it is then, or null when
// that is gone.
//
//ts:export ChatChangeDone
type ChatChangeDone struct {
	Change agentsession.Change `json:"change"`
	Task   *store.Task         `json:"task"`
}

// DoChangeOnce does what the agent of a chat has asked for, for the person who presses. Whoever asks
// again gets what has become of it.
func (b *Board) DoChangeOnce(ctx context.Context, chat string, of *agentsession.ConversationStore, id string, start bool) (done ChatChangeDone, refused *Refusal) {
	b.changing.Lock()
	defer b.changing.Unlock()
	c, refused := b.changeOf(ctx, chat, of, id)
	switch {
	case refused != nil:
		return done, refused
	case c.State == agentsession.ChangeRefused:
		return done, &Refusal{Failure: failChangeRefused, Details: map[string]any{"why": c.Why}}
	case c.State == agentsession.ChangeOpen:
		if refused := b.do(ctx, chatHand{chat: chat, starts: start}, &c); refused != nil {
			return done, refused
		}
		settle(of, c)
	}
	done.Change = c
	if id, err := uuid.Parse(c.Task); err == nil {
		if found, there := b.Store.FindTask(ctx, id); there {
			done.Task = &found.Task
		}
	}
	return done, nil
}
