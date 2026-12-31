// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"cmp"

	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/store"
)

// Package-level aliases for SandboxActivity constants to reduce verbosity
// throughout the runner package.
const (
	activityImplementation = store.SandboxActivityImplementation
	activityTitle          = store.SandboxActivityTitle
	activityOversight      = store.SandboxActivityOversight
	activityCommitMessage  = store.SandboxActivityCommitMessage
)

// settings returns those of the env file, or the ones that are tried. A file that cannot be read
// has none. The programs are those that the backend starts, so a new place for one counts after a
// restart.
func (r *Runner) settings() envconfig.Config {
	var cfg envconfig.Config
	if r.entered != nil {
		cfg = r.entered.Config()
	} else if r.envFile != "" {
		if read, err := envconfig.Parse(r.envFile); err == nil {
			cfg = read
		}
	}
	cfg.Binaries = r.binaries
	return cfg
}

// ownChoice is what a person has chosen for the work of a task.
func ownChoice(task *store.Task) harness.Choice {
	id := task.SandboxByActivity[activityImplementation]
	if !id.IsValid() {
		id = task.Sandbox
	}
	if !id.IsValid() {
		id = ""
	}
	return harness.Choice{Model: task.EffectiveModel(), Harness: id}
}

// choiceOfRole is what an agent always runs on, if anything.
func choiceOfRole(role AgentRole) harness.Choice {
	id := harness.NormalizeID(role.Harness)
	if !id.IsValid() {
		id = ""
	}
	return harness.Choice{Model: role.Model, Harness: id}
}

// choiceFor returns what was chosen for an agent: by its role, by its task for this
// activity, and by the settings for this activity. What was chosen for the work of the task
// counts for the agents that work in its folders. The zero value is the default of the
// settings.
func choiceFor(settings envconfig.Config, role AgentRole, task *store.Task) harness.Choice {
	if own := choiceOfRole(role); !own.IsZero() {
		return own
	}
	binding := bindingFor(role)
	configured := settings.ChoiceFor(binding.Activity)
	if task == nil {
		return configured
	}
	if isSmall(binding, task) {
		return settings.ChoiceFor(activityTitle)
	}
	if binding.Activity == activityImplementation {
		return cmp.Or(ownChoice(task), configured)
	}
	if id := task.SandboxByActivity[binding.Activity]; id.IsValid() {
		return harness.Choice{Harness: id}
	}
	if binding.Workspace {
		return cmp.Or(configured, ownChoice(task))
	}
	return configured
}

// isSmall reports whether an agent does a part that its lead takes for simple work. The model for
// titles and summaries does it.
func isSmall(binding agentBinding, task *store.Task) bool {
	return binding.Activity == activityImplementation && task != nil && task.IsPart() && task.Part.Small
}

// needOf returns what the work of a role asks of a harness. The task is nil for work that is about
// none.
func needOf(role AgentRole, task *store.Task) harness.Need {
	binding := bindingFor(role)
	return harness.Need{Works: binding.Workspace, Toolless: binding.OnlyAnswers, Apart: !binding.Workspace, Small: envconfig.IsSmall(binding.Activity) || isSmall(binding, task)}
}
