// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"

	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

// create makes tasks of the board, for whoever wants them, see [work.Work.Create]. One that
// names no workflow gets the one that the workspace has now, so what is planned stays as it is
// when that changes. Work that takes other work back needs no agent as a rule, and has none to
// choose. One without a title is named, unless it runs at once: that is one of many of a
// routine, and is called like it.
func (b *Board) create(ctx context.Context, by store.Trigger, then work.Then, opts ...store.TaskCreateOptions) ([]store.Task, error) {
	usual := b.record().Workflow
	if !b.hasWorkflow(usual) {
		usual = ""
	}
	for i := range opts {
		if o := &opts[i]; o.FlowID == "" && o.TakesBack == nil {
			o.FlowID = usual
		}
	}
	tasks, err := b.work.Create(ctx, by, then, opts...)
	for _, t := range tasks {
		if t.Title == "" && then != work.Run {
			b.runner.GenerateTitleBackground(t.ID, t.Prompt)
		}
	}
	return tasks, err
}

// whenMade is what comes after a task that a person has written.
func whenMade(starts bool) work.Then {
	if starts {
		return work.Start
	}
	return work.Wait
}

// createOne is create for a single task. It is nil when it was not made.
func (b *Board) createOne(ctx context.Context, by store.Trigger, then work.Then, opts store.TaskCreateOptions) (*store.Task, error) {
	tasks, err := b.create(ctx, by, then, opts)
	if len(tasks) == 0 {
		return nil, err
	}
	return &tasks[0], err
}
