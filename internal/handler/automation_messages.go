// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/watcher"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

// startPostman has the tasks of the board go on when a message waits that makes
// them, and the parts of tasks begin. No switch is needed for that: whoever wrote the message
// wants it read, and whoever started a task wants all of it done. The interval is for what no
// change announces, such as room that a changed limit made.
func (b *Board) startPostman(ctx context.Context) {
	b.startWatcher(ctx, "messages", watcher.Config{
		Wake:     &b.boards.changed,
		Interval: constants.AutoPromoteInterval,
		Init:     b.deliver, // what waited when the server stopped
		Action:   b.deliver,
	})
}

func (b *Board) deliver(ctx context.Context) { b.goOnFirst(ctx) }

// goOnFirst tells the tasks that wait for one that is over what became of it. Then it
// starts the tasks that their person has written to, and as long as there is room
// those that another task has asked something or answered, or that have news of their parts, and
// after them the parts that can begin, if the rules let one start without a person.
//
// comeFirst reports whether one of these has come since, for a caller that is about to start
// something else: the room that an agent leaves is for whom it calls with its end. The change that
// brought it has the board look again.
func (b *Board) goOnFirst(ctx context.Context) (comeFirst func() bool) {
	if err := b.store.SettleLetters(ctx); err != nil {
		logger.Handler.Error("tasks were not told what became of others", "workspace", b.id, "error", err)
	}
	var spoken, waiting []uuid.UUID
	for _, t := range b.store.ListWork(ctx, store.TaskStatusWaiting, store.TaskStatusFailed, store.TaskStatusDone) {
		switch {
		case t.HasNews():
			spoken = append(spoken, t.ID)
		case len(t.WaitingMessages()) > 0:
			waiting = append(waiting, t.ID)
		}
	}
	parts := b.store.ReadyParts(ctx)
	wentOn := func(id uuid.UUID, err error) error {
		if err != nil && !work.IsRefusal(err) {
			logger.Handler.Error("a task does not go on with its messages", "task", id, "error", err)
		}
		return err
	}
	for _, id := range spoken {
		_ = wentOn(id, b.work.GoOn(ctx, id, "", (*store.Task).HasNews)) // the others go on all the same
	}
	limit, may := b.record().TurnsAlone(), b.may(rules.Start)
	// tried are those that could go on and do not start for a reason of their own, which do not
	// hold the others. Those that had no room, or came after another one, still come before others a
	// moment later, and so do those that nobody had called yet.
	tried := map[uuid.UUID]bool{}
	b.whileRoom(waiting, func(id uuid.UUID) error {
		called := false
		err := b.work.GoOnWithRoom(ctx, id, func(t *store.Task) bool {
			called = may && t.IsAsked(limit)
			return called
		})
		tried[id] = called && err != nil
		return wentOn(id, err)
	})
	isNew := func(t store.Task) bool { return !tried[t.ID] }
	asked := func() bool {
		return slices.ContainsFunc(b.store.ListWork(ctx, store.TaskStatusWaiting, store.TaskStatusFailed), func(t store.Task) bool { return isNew(t) && t.IsAsked(limit) })
	}
	ready := make([]uuid.UUID, len(parts))
	for i, part := range parts {
		ready[i] = part.ID
	}
	b.whileRoom(ready, func(id uuid.UUID) error {
		called := false
		err := b.work.Start(ctx, id, store.TriggerAutoPromote, func(t *store.Task) bool {
			called = may && b.store.CanBegin(t) && !asked()
			return called
		})
		tried[id] = called && err != nil
		return wentOn(id, err)
	})
	return func() bool { return may && (asked() || slices.ContainsFunc(b.store.ReadyParts(ctx), isNew)) }
}
