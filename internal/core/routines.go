// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"slices"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/optional"
	"latere.ai/x/wallfacer/internal/schedule"
	"latere.ai/x/wallfacer/internal/store"
)

// RoutineResponse is a routine as the answers have it that make or change one. All of them
// are in the answer of GET …/tasks.
//
//ts:export Routine
type RoutineResponse struct {
	ID     uuid.UUID `json:"id"`
	Title  string    `json:"title"` // empty when it was given none
	Prompt string    `json:"prompt"`

	// What the tasks of the routine are given besides the prompt.
	Files             []attachment.File                    `json:"files,omitempty"`
	Criteria          string                               `json:"criteria"`
	Budget            store.Budget                         `json:"budget,omitzero"`
	Model             string                               `json:"model"`   // empty for the default
	Sandbox           harness.ID                           `json:"sandbox"` // empty for the default
	SandboxByActivity map[store.SandboxActivity]harness.ID `json:"sandbox_by_activity,omitempty"`

	Project                string         `json:"project,omitempty"` // that of its tasks as well
	Tags                   []string       `json:"tags,omitempty"`
	Kind                   store.TaskKind `json:"kind"`
	RoutineIntervalSeconds int            `json:"routine_interval_seconds"` // 0 for a routine with a time of day
	// RoutineDaily is the time of day at which the routine runs, in place of an
	// interval.
	RoutineDaily       *schedule.Daily `json:"routine_daily,omitzero"`
	RoutineEnabled     bool            `json:"routine_enabled"`
	RoutineNextRun     *time.Time      `json:"routine_next_run,omitempty"`
	RoutineLastFiredAt *time.Time      `json:"routine_last_fired_at,omitempty"`
	// RoutineSpawnFlow is the flow of the tasks the routine creates, and empty for that of the
	// workspace.
	RoutineSpawnFlow string    `json:"routine_spawn_flow,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// RoutineResponse returns a routine as the console shows it.
func (a *App) RoutineResponse(t *store.Task) RoutineResponse {
	return RoutineResponse{
		ID:                     t.ID,
		Title:                  t.Title,
		Prompt:                 t.Prompt,
		Files:                  t.Files,
		Criteria:               t.Criteria,
		Budget:                 t.Budget,
		Model:                  optional.Value(t.ModelOverride),
		Sandbox:                t.Sandbox,
		SandboxByActivity:      t.SandboxByActivity,
		Project:                t.Project,
		Tags:                   slices.Clone(t.Tags),
		Kind:                   t.Kind,
		RoutineIntervalSeconds: t.RoutineIntervalSeconds,
		RoutineDaily:           t.RoutineDaily,
		RoutineEnabled:         t.RoutineEnabled,
		RoutineNextRun:         t.RoutineNextRun,
		RoutineLastFiredAt:     t.RoutineLastFiredAt,
		RoutineSpawnFlow:       t.RoutineSpawnFlow,
		CreatedAt:              t.CreatedAt,
		UpdatedAt:              t.UpdatedAt,
	}
}
