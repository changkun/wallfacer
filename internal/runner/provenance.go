// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"cmp"
	"time"

	"latere.ai/x/wallfacer/internal/flow"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/store"
)

// worksOn returns what the work of a task runs on. A task that goes on in a conversation
// stays on the harness that has it, also when the settings have changed since, until its
// person chooses something else for it.
func (r *Runner) worksOn(task *store.Task, f flow.Flow, goesOn bool) harness.Pick {
	settings, own := r.settings(), ownChoice(task)
	computer, chosen := settings.Computer(), cmp.Or(own, settings.ChoiceFor(activityImplementation))
	if f.Agentic {
		on, _ := computer.Stay(harness.Topos, chosen, harness.Need{}) // the run says what it lacks
		return on
	}
	need := harness.Need{Works: true, Turns: f.Slug != "implement"}
	if before := task.Environment; goesOn && before != nil && before.Sandbox.IsValid() && before.Chosen == own {
		if on, err := computer.Stay(before.Sandbox, chosen, need); err == nil {
			return on
		}
	}
	on, _ := computer.For(chosen, need) // see runAgent
	return on
}

// environment records what the work of a task runs with, so that a person can see later what
// changed between two runs.
func (r *Runner) environment(task *store.Task, on harness.Pick) store.ExecutionEnvironment {
	return store.ExecutionEnvironment{
		RecordedAt: time.Now(), Sandbox: on.Harness, ModelName: on.Model, Chosen: ownChoice(task),
		APIBaseURL: r.settings().BaseURL,
	}
}
