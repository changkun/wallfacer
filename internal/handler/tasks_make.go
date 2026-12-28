// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"

	"latere.ai/x/wallfacer/internal/store"
)

// create makes tasks of the board, for whoever wants them. One that names no workflow gets the
// one that the workspace has now, so what is planned stays as it is when that changes. Work
// that takes other work back needs no agent as a rule, and has none to choose.
func (b *Board) create(ctx context.Context, opts ...store.TaskCreateOptions) ([]store.Task, error) {
	usual := b.record().Workflow
	if !b.hasWorkflow(usual) {
		usual = ""
	}
	for i := range opts {
		if o := &opts[i]; o.FlowID == "" && o.Kind != store.TaskKindRoutine && o.TakesBack == nil {
			o.FlowID = usual
		}
	}
	return b.store.CreateTasks(ctx, opts)
}

func (b *Board) createOne(ctx context.Context, opts store.TaskCreateOptions) (*store.Task, error) {
	tasks, err := b.create(ctx, opts)
	if err != nil {
		return nil, err
	}
	return &tasks[0], nil
}
