// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/store"
)

// did is what the history of a task says of a change that no person has pressed for. A message
// says itself who has written it.
var did = map[agentsession.ChangeKind]string{
	agentsession.ChangeTask:  "The agent of the chat “%s” created this task.",
	agentsession.ChangeStart: "The agent of the chat “%s” started this task.",
	agentsession.ChangeAfter: "The agent of the chat “%s” changed what blocks this task.",
	agentsession.ChangeFirst: "The agent of the chat “%s” moved this task to the top of the backlog.",
	agentsession.ChangeStop:  "The agent of the chat “%s” stopped the agent of this task.",
}

// goesAlone reports whether the agent of a chat changes the board without a press.
func (b *Board) goesAlone(ctx context.Context, chat string) bool {
	id := b.projectOfChat(ctx, chat)
	p, err := b.store.Projects().Find(id)
	if err != nil {
		slog.Warn("chat: the agent asks first, because its project cannot be read", "thread", chat, "project", id, "err", err)
	}
	return p.Alone && b.may(rules.Start)
}

// doAlone has the changes of an answer done that need no press, in the name of the person who has
// sent the message. What cannot be done is refused, with the sentence that a person would get.
// To give a task up throws its work away, so that always waits for a person.
func (d chatDesk) doAlone(ctx context.Context, changes []agentsession.Change) {
	if len(changes) == 0 || !d.b.goesAlone(ctx, d.chat) {
		return
	}
	hand := chatHand{chat: d.chat, own: true, starts: true}
	if meta, err := d.b.agentSession.Sessions().Meta(d.chat); err == nil {
		hand.name = meta.Name
	}
	ctx = stampEventActor(ctx) // a message that has waited came with no request
	d.b.changing.Lock()
	defer d.b.changing.Unlock()
	for _, i := range inOrder(changes) {
		c := &changes[i]
		if c.State != agentsession.ChangeOpen || c.Kind == agentsession.ChangeCancel {
			continue
		}
		showMade(c, d.b.madeIn(ctx, d.chat)) // what it waits for can have been made just now
		if c.State == agentsession.ChangeDone {
			continue // proposed before, and made then
		}
		if refused := d.b.do(ctx, hand, c); refused != nil {
			if refused.failure.Status() >= http.StatusInternalServerError {
				slog.Error("chat: a change of the board was not made", "thread", d.chat, "change", c.Said(), "code", refused.failure.Code(), "err", refused.cause)
			}
			c.Refuse(refused.sentence())
		} else if says := did[c.Kind]; says != "" {
			d.b.insertEventOrLog(ctx, d.b.store, uuid.MustParse(c.Task), store.EventTypeSystem,
				map[string]string{"result": fmt.Sprintf(says, hand.name)})
		}
		settle(d.of, *c)
	}
}

// inOrder returns the places of the changes, each new task after those of the same answer that
// it waits for. None waits for itself, see [agentsession.ReadChanges].
func inOrder(changes []agentsession.Change) (order []int) {
	var visit func(i int)
	visit = func(i int) {
		if slices.Contains(order, i) || changes[i].State != agentsession.ChangeOpen {
			return
		}
		for _, a := range changes[i].After {
			if first := slices.IndexFunc(changes, func(c agentsession.Change) bool { return c.ID == a.Change }); first >= 0 {
				visit(first)
			}
		}
		order = append(order, i)
	}
	for i := range changes {
		visit(i)
	}
	return order
}
