// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"

	"github.com/google/uuid"
	"latere.ai/x/pkg/watcher"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/store"
)

// startPostman has the tasks of the board go on when a message waits that makes
// them. No switch is needed for that: whoever wrote the message wants it read. The
// interval is for what no change announces, such as room that a changed limit made.
func (b *Board) startPostman(ctx context.Context) {
	b.startWatcher(ctx, "messages", watcher.Config{
		Wake:     b.boards.changed,
		Interval: constants.AutoPromoteInterval,
		Init:     b.deliver, // what waited when the server stopped
		Action:   b.deliver,
	})
}

// deliver tells the tasks that wait for one that is over what became of it. Then it
// starts the tasks that their person has written to, and as long as there is room
// those that another task has asked something or answered, if the rules let one start
// without a person.
func (b *Board) deliver(ctx context.Context) {
	if err := b.store.SettleLetters(ctx); err != nil {
		logger.Handler.Error("tasks were not told what became of others", "workspace", b.id, "error", err)
	}
	var spoken, waiting []uuid.UUID
	for _, status := range []store.TaskStatus{store.TaskStatusWaiting, store.TaskStatusFailed, store.TaskStatusDone} {
		for _, t := range b.store.ListTasksByStatus(ctx, status) {
			switch {
			case t.HasNews():
				spoken = append(spoken, t.ID)
			case len(t.WaitingMessages()) > 0:
				waiting = append(waiting, t.ID)
			}
		}
	}
	if len(spoken)+len(waiting) == 0 {
		return
	}
	limit, may := b.record().TurnsAlone(), b.may(rules.Start)
	asked := func(t *store.Task) bool { return may && t.IsAsked(limit) }

	promoteMu.Lock()
	defer promoteMu.Unlock()
	for _, id := range spoken {
		b.goOn(ctx, id, (*store.Task).HasNews)
	}
	b.whileRoom(waiting, func(id uuid.UUID) bool {
		t, err := b.store.GetTask(ctx, id)
		return err == nil && asked(t)
	}, func(id uuid.UUID) error { b.goOn(ctx, id, asked); return nil })
}

// goOn has a task go on with the messages that wait, if the condition still holds.
// The caller holds promoteMu.
func (b *Board) goOn(ctx context.Context, id uuid.UUID, when func(*store.Task) bool) {
	goesOn, err := b.store.Wake(ctx, id, when)
	if err != nil {
		logger.Handler.Error("a task does not go on with its messages", "task", id, "error", err)
	}
	if goesOn {
		b.wake(id)
	}
}

// wake starts the agent of a task that a message has put to work.
func (b *Board) wake(id uuid.UUID) {
	b.diffCache.invalidate(id)
	b.cascadeUnarchiveThreadsForTask(id.String()) // one that was done may have been in the archive
	b.runner.RunBackground(id)
}
