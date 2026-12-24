// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// taskRecord writes what happens to a task into the store that holds it. Its
// context has no end: what happened is on record whether or not the work that
// led to it ran out of time.
//
// Events tell a person how a task got where it is, and nothing is decided from
// them. One that the store refuses is logged here, and the task goes on.
type taskRecord struct {
	ctx   context.Context
	store *store.Store
	id    uuid.UUID
}

func (r *Runner) record(taskID uuid.UUID) taskRecord {
	return r.recordIn(r.taskStore(taskID), taskID)
}

// recordIn is record for a store that the workspaces do not list yet.
func (r *Runner) recordIn(s *store.Store, taskID uuid.UUID) taskRecord {
	return taskRecord{context.WithoutCancel(r.shutdownCtx), s, taskID}
}

// check logs a write that the store refused.
func (t taskRecord) check(what string, err error) {
	if err != nil {
		logger.Runner.Error("the store refused "+what, "task", t.id, "error", err)
	}
}

func (t taskRecord) event(kind store.EventType, data any) {
	t.check("an event", t.store.InsertEvent(t.ctx, t.id, kind, data))
}

// note adds a line to the task's timeline.
func (t taskRecord) note(text string) {
	t.event(store.EventTypeSystem, map[string]string{"result": text})
}

// span marks the beginning of a phase and returns what marks its end.
func (t taskRecord) span(phase, label string) (end func()) {
	data := store.SpanData{Phase: phase, Label: label}
	t.event(store.EventTypeSpanStart, data)
	return func() { t.event(store.EventTypeSpanEnd, data) }
}

// move changes the task's status and records the change. The event is written
// only for a change that is stored.
func (t taskRecord) move(to store.TaskStatus, trigger store.Trigger) error {
	return t.change(to, trigger, t.store.UpdateTaskStatus)
}

// force is move without the rules on which status may follow which, for a task
// that a restart or a sync left in between.
func (t taskRecord) force(to store.TaskStatus, trigger store.Trigger) error {
	return t.change(to, trigger, t.store.ForceUpdateTaskStatus)
}

func (t taskRecord) change(to store.TaskStatus, trigger store.Trigger, set func(context.Context, uuid.UUID, store.TaskStatus) error) error {
	task, err := t.store.GetTask(t.ctx, t.id)
	if err == nil {
		err = set(t.ctx, t.id, to)
	}
	if err != nil {
		logger.Runner.Error("the task keeps its status", "task", t.id, "to", to, "error", err)
		return err
	}
	t.event(store.EventTypeStateChange, store.NewStateChangeData(task.Status, to, trigger, nil))
	return nil
}
