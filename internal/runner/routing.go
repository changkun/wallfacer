// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"cmp"
	"strings"

	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/store"
)

// Package-level aliases for SandboxActivity constants to reduce verbosity
// in sandbox routing call sites throughout the runner package.
const (
	activityImplementation = store.SandboxActivityImplementation
	activityTesting        = store.SandboxActivityTesting
	activityTitle          = store.SandboxActivityTitle
	activityOversight      = store.SandboxActivityOversight
	activityCommitMessage  = store.SandboxActivityCommitMessage
)

// sandboxForTask returns the resolved sandbox type for the task's implementation activity.
// Shorthand for sandboxForTaskActivity(task, activityImplementation).
func (r *Runner) sandboxForTask(task *store.Task) harness.ID {
	return r.sandboxForTaskActivity(task, activityImplementation)
}

// sandboxForTaskActivity resolves the sandbox type for a given task and activity.
// Resolution priority: per-task per-activity override → per-task sandbox → env-file
// per-activity setting → env-file default sandbox → the configured default harness
// (harness.Default(), the final fallback). Keying the fallback on Default() rather
// than a literal harness.Claude is what lets the native default change without
// touching this resolver.
//
// The testing activity never resolves to an in-process harness. A test run is a
// verification step driven by the subprocess turn loop, which an in-process
// harness cannot serve, so a tier that names one is skipped for testing and the
// next tier decides. A task pinned to topos is therefore verified by the
// configured default subprocess harness.
func (r *Runner) sandboxForTaskActivity(task *store.Task, activity store.SandboxActivity) harness.ID {
	if task == nil {
		return harness.Default()
	}
	activity = store.SandboxActivity(strings.ToLower(strings.TrimSpace(string(activity))))
	skip := func(sb harness.ID) bool {
		return activity == activityTesting && harness.InProcess(sb)
	}
	if task.SandboxByActivity != nil {
		if sb, ok := task.SandboxByActivity[activity]; ok && sb.IsValid() && !skip(sb) {
			return sb
		}
	}
	if task.Sandbox.IsValid() && !skip(task.Sandbox) {
		return task.Sandbox
	}
	if sb := r.sandboxFromEnvForActivity(activity); sb != "" && !skip(sb) {
		return sb
	}
	return harness.Default()
}

// sandboxFromEnvForActivity reads the env-file sandbox routing for a specific activity.
// Falls back to cfg.DefaultSandbox when no activity-specific override is set.
// Returns "" when the env file is absent or unparseable.
func (r *Runner) sandboxFromEnvForActivity(activity store.SandboxActivity) harness.ID {
	if r.envFile == "" {
		return ""
	}
	cfg, err := envconfig.Parse(r.envFile)
	if err != nil {
		return ""
	}
	activity = store.SandboxActivity(strings.ToLower(strings.TrimSpace(string(activity))))
	switch activity {
	case activityImplementation:
		if cfg.ImplementationSandbox != "" {
			return cfg.ImplementationSandbox
		}
	case activityTesting:
		if cfg.TestingSandbox != "" {
			return cfg.TestingSandbox
		}
	case activityTitle:
		if cfg.TitleSandbox != "" {
			return cfg.TitleSandbox
		}
	case activityOversight:
		if cfg.OversightSandbox != "" {
			return cfg.OversightSandbox
		}
	case activityCommitMessage:
		if cfg.CommitMessageSandbox != "" {
			return cfg.CommitMessageSandbox
		}
	}
	return cfg.DefaultSandbox
}

// modelFromEnvForSandbox returns the default model that the env file sets for
// the harness, or "" when the harness chooses its model itself.
func (r *Runner) modelFromEnvForSandbox(sb harness.ID) string {
	model, _ := r.modelsFromEnv(sb)
	return model
}

// titleModelFromEnvForSandbox returns the model that the env file sets for
// titles, which is the default model unless it names another one.
func (r *Runner) titleModelFromEnvForSandbox(sb harness.ID) string {
	model, title := r.modelsFromEnv(sb)
	return cmp.Or(title, model)
}

// modelsFromEnv returns the default model and the title model that the env file
// sets for the harness. The env file has models for Claude, which agents in
// this process use as well, and for Codex. The name of a Claude model means
// nothing to the others.
func (r *Runner) modelsFromEnv(sb harness.ID) (model, title string) {
	if r.envFile == "" {
		return "", ""
	}
	cfg, err := envconfig.Parse(r.envFile)
	if err != nil {
		return "", ""
	}
	switch sb {
	case harness.Claude, harness.Topos:
		return cfg.DefaultModel, cfg.TitleModel
	case harness.Codex:
		return cfg.CodexDefaultModel, cfg.CodexTitleModel
	default:
		return "", ""
	}
}
