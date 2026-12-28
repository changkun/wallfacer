// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"time"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/store"
)

// environment records what the work of a task runs with, so that a person can see later what
// changed between two runs.
func (r *Runner) environment(task *store.Task, on harness.Pick) store.ExecutionEnvironment {
	return store.ExecutionEnvironment{
		RecordedAt: time.Now(), Sandbox: on.Harness, ModelName: on.Model, Chosen: ownChoice(task),
		APIBaseURL: r.settings().BaseURL,
	}
}
