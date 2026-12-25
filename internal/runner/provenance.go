// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"time"

	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/store"
)

// captureExecutionEnvironment snapshots the runtime environment at the start of
// a task execution. The returned record is persisted via UpdateTaskEnvironment
// so that reproducibility auditing can identify what changed between runs.
// Individual field capture failures (missing env file, unavailable image digest)
// are silently tolerated: the environment is best-effort metadata that must
// never prevent a task from executing.
func (r *Runner) captureExecutionEnvironment(task store.Task) store.ExecutionEnvironment {
	env := store.ExecutionEnvironment{
		RecordedAt: time.Now(),
	}

	env.Sandbox = r.sandboxForTaskActivity(&task, activityImplementation)

	// The model of the harness in the env file, unless the task names one.
	if r.envFile != "" {
		cfg, _ := envconfig.Parse(r.envFile)
		env.ModelName = r.modelFromEnvForSandbox(env.Sandbox)
		env.APIBaseURL = cfg.BaseURL
	}
	if model := task.EffectiveModel(); model != "" {
		env.ModelName = model
	}
	return env
}
