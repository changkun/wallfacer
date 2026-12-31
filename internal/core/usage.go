// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/analytics"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

var failAnalyticsWorkspace = failure.New(failure.Invalid, "analytics_folder_without_tasks",
	"No tasks have used this folder. Choose another one.")

// withTurns adds to a task what each of its turns has used.
func (b *Board) withTurns(ctx context.Context, t store.Task) analytics.Task {
	turns, err := b.Store.GetTurnUsages(t.ID)
	if err != nil {
		// What was spent is still known from the task, only not when.
		logger.Core.WarnContext(ctx, "analytics: read the turns of a task", "task", t.ID, "error", err)
	}
	return analytics.Task{Task: t, Turns: turns}
}

// SpentIn reports what the workspace spent in a period: its tasks, archived ones included, and its
// chats. With a folder, only the tasks that worked in it count, and no chats, which belong to no folder.
func (b *Board) SpentIn(ctx context.Context, p analytics.Period, folder string) (analytics.Report, *Refusal) {
	parts := map[uuid.UUID][]analytics.Task{}
	for _, t := range b.Store.ListWork(ctx) {
		if t.IsPart() {
			parts[t.Part.Lead] = append(parts[t.Part.Lead], b.withTurns(ctx, t))
		}
	}
	var tasks []analytics.Task
	for _, t := range b.Store.ListTasks(ctx, true) {
		if _, in := t.WorktreePaths[folder]; folder != "" && !in {
			continue
		}
		task := b.withTurns(ctx, t)
		task.Parts = parts[t.ID]
		tasks = append(tasks, task)
	}
	if folder != "" && len(tasks) == 0 {
		return analytics.Report{}, &Refusal{Failure: failAnalyticsWorkspace}
	}
	folders := b.Folders()
	var chats []store.TurnUsageRecord
	var err error
	if folder == "" && len(folders) > 0 && b.configDir != "" {
		if chats, err = store.ReadAgentSessionUsage(b.configDir, b.key, time.Time{}); err != nil {
			return analytics.Report{}, &Refusal{Failure: failure.Internal, Cause: err}
		}
	}
	return analytics.Of(p, folders, tasks, chats), nil
}
