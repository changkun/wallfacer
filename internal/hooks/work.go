// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package hooks

// Outcome is how a run of a hook has ended.
//
//ts:export HookOutcome
type Outcome string

// The ends of a run.
const (
	Passed Outcome = "passed"
	Failed Outcome = "failed"
	// Impossible is a command that is not there or takes too long. It says nothing about the
	// work, so an agent that heard of it would change good code.
	Impossible Outcome = "impossible"
	Stopped    Outcome = "stopped" // by a person, or because the server ended
)

// Work is what a hook runs on.
type Work struct {
	Task   string // its ID
	Moment Moment
	Folder string // the repository, or another folder of the person
	Copy   string // that of the task, in which the command runs
	Base   string // the commit that the work is on, or empty
	Commit string // the last one of the work, or empty
	// Version is that of a release, or empty.
	Version string
}

// Variables are what a command hears of the work.
func (w Work) Variables() []string {
	env := []string{"WALLFACER_MOMENT=" + string(w.Moment), "WALLFACER_TASK=" + w.Task, "WALLFACER_FOLDER=" + w.Folder}
	if w.Base != "" {
		env = append(env, "WALLFACER_BASE="+w.Base)
	}
	if w.Commit != "" {
		env = append(env, "WALLFACER_COMMIT="+w.Commit)
	}
	if w.Version != "" {
		env = append(env, "WALLFACER_VERSION="+w.Version)
	}
	return env
}
