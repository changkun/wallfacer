// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"log/slog"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

var (
	failTaskStarted = newFailure(http.StatusConflict, "task_started",
		"This task is no longer in the backlog.")
	failTaskHeldByTeam = newFailure(http.StatusConflict, "task_held_by_team",
		"Another person has this task or has changed it. A person has to start it.")
	failChangeWaits = newFailure(http.StatusConflict, "chat_change_waits",
		"This task waits for another one of the same answer, which is not on the board. Add that one first.")
)

// chatHand has the changes of a chat done: for a person who presses, or on its own for the
// agent, in the name of the person who has sent the message.
type chatHand struct {
	chat   string
	own    bool
	name   string // of the chat, when it is on its own
	starts bool   // whether a new task starts
}

func (h chatHand) trigger() store.Trigger {
	if h.own {
		return store.TriggerChat
	}
	return store.TriggerUser
}

// doChange has each kind of change done as a press on the board does it. What is not here is not
// for an agent, and was refused when the answer was read.
var doChange = map[agentsession.ChangeKind]func(*Board, context.Context, chatHand, *store.Task, agentsession.Change) *refusal{
	agentsession.ChangeStart:   (*Board).startForChat,
	agentsession.ChangeMessage: (*Board).writeForChat,
	agentsession.ChangeAfter:   (*Board).putAfter,
	agentsession.ChangeFirst: func(b *Board, ctx context.Context, _ chatHand, t *store.Task, _ agentsession.Change) *refusal {
		return moveRefusal(b.move(ctx, t.ID, nil))
	},
	agentsession.ChangeStop: func(b *Board, ctx context.Context, _ chatHand, t *store.Task, _ agentsession.Change) *refusal {
		return b.stop(ctx, t.ID)
	},
	agentsession.ChangeCancel: func(b *Board, ctx context.Context, _ chatHand, t *store.Task, _ agentsession.Change) *refusal {
		return b.changeTask(ctx, b.store, t.ID, &taskChange{Status: new(store.TaskStatusCancelled)})
	},
}

// do has a change done, and says in it that it is.
func (b *Board) do(ctx context.Context, hand chatHand, c *agentsession.Change) *refusal {
	if c.Kind == agentsession.ChangeTask {
		task, refused := b.makeOf(ctx, hand, *c)
		if refused != nil {
			return refused
		}
		c.Task = task.ID.String()
	} else {
		task, refused := b.taskOfChange(ctx, hand.chat, c.Task)
		if refused == nil {
			refused = doChange[c.Kind](b, ctx, hand, task, *c)
		}
		if refused != nil {
			return refused
		}
	}
	c.State = agentsession.ChangeDone
	return nil
}

// makeOf makes the task that an agent has proposed, or returns the one that was made of it.
func (b *Board) makeOf(ctx context.Context, hand chatHand, c agentsession.Change) (*store.Task, *refusal) {
	if there := b.madeIn(ctx, hand.chat)[c.ID]; there != "" {
		return b.taskOfChange(ctx, hand.chat, there)
	}
	first, refused := comeFirst(c)
	if refused != nil {
		return nil, refused
	}
	if refused := checkDependencies(ctx, b.store, uuid.Nil, first); refused != nil {
		return nil, refused
	}
	opts := store.TaskCreateOptions{
		Title: c.Title, Prompt: c.Text, DependsOn: first, FromChat: &store.ChatOrigin{Chat: hand.chat, Proposal: c.ID},
		Project: b.projectAfter(b.projectOfChat(ctx, hand.chat)),
	}
	setOwner(ctx, &opts)
	then := work.Wait
	if hand.starts {
		then = work.WhenReady
	}
	task, err := b.createOne(ctx, hand.trigger(), then, opts)
	if err != nil {
		return nil, &refusal{failure: failTaskNotSaved, cause: err}
	}
	return task, nil
}

// comeFirst returns the IDs of the tasks that a change names as the ones to land first.
func comeFirst(c agentsession.Change) (ids []string, refused *refusal) {
	for _, a := range c.After {
		if a.Task == "" {
			return nil, &refusal{failure: failChangeWaits, details: map[string]any{"title": a.Title}}
		}
		ids = append(ids, a.Task)
	}
	return ids, nil
}

// taskOfChange returns a task of the project of the chat that the person sees.
func (b *Board) taskOfChange(ctx context.Context, chat, id string) (*store.Task, *refusal) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return nil, &refusal{failure: failTaskNotFound, cause: err}
	}
	found, ok := b.store.FindTask(ctx, principalFrom(ctx), parsed)
	if !ok || found.Project != b.projectOfChat(ctx, chat) {
		return nil, &refusal{failure: failTaskNotFound}
	}
	return &found.Task, nil
}

func (b *Board) startForChat(ctx context.Context, hand chatHand, t *store.Task, _ agentsession.Change) *refusal {
	switch {
	case t.Status != store.TaskStatusBacklog:
		return &refusal{failure: failTaskStarted}
	case !hand.own:
		return b.changeTask(ctx, b.store, t.ID, &taskChange{Status: new(store.TaskStatusInProgress)})
	case b.isHeldByTeam(t): // a person who starts it has read what it says
		return &refusal{failure: failTaskHeldByTeam}
	}
	if refused := b.checkMove(t, store.TaskStatusInProgress); refused != nil {
		return refused
	}
	return workRefusal(b.work.StartWhenReady(ctx, t.ID, store.TriggerChat), failTaskStarted)
}

func (b *Board) writeForChat(ctx context.Context, hand chatHand, t *store.Task, c agentsession.Change) *refusal {
	from := store.Sender{Kind: store.FromPerson}
	if hand.own {
		from.Chat, from.Name = hand.chat, hand.name
	}
	_, err := b.work.Tell(ctx, t.ID, work.Word{From: from, Text: c.Text})
	return workRefusal(err, failTaskNotStopped)
}

// putAfter has a task wait for others besides those that it waits for already.
func (b *Board) putAfter(ctx context.Context, _ chatHand, t *store.Task, c agentsession.Change) *refusal {
	if t.Status != store.TaskStatusBacklog {
		return &refusal{failure: failTaskStarted}
	}
	first, refused := comeFirst(c)
	if refused != nil {
		return refused
	}
	all := slices.Clone(t.DependsOn)
	for _, id := range first {
		if !slices.Contains(all, id) {
			all = append(all, id)
		}
	}
	return b.changeTask(ctx, b.store, t.ID, &taskChange{DependsOn: &all})
}

// settle keeps what became of a change. That a task was made says the task itself, for as long
// as it is there.
func settle(of *agentsession.ConversationStore, c agentsession.Change) {
	if c.Kind == agentsession.ChangeTask && c.State == agentsession.ChangeDone {
		return
	}
	if err := of.Settle(c); err != nil {
		// It has happened all the same, and the board shows it.
		slog.Error("chat: a change of the board is offered again that was done", "change", c.Said(), "err", err)
	}
}
