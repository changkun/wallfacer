// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package place

import (
	"context"
	"io"

	"latere.ai/x/wallfacer/internal/harness"
)

// Agents do work at a place. How many work at once is the matter of the place: it makes the others
// wait.
type Agents interface {
	// Ask has an agent do a run, and returns the exit code of its program when it has ended. While the
	// agent works, told gets what it does. The end of ctx ends the agent at once.
	//
	// The error is a [NotStarted] when no agent has worked. Any other says that how the program has
	// ended, or the rest of what the agent has said, is not known.
	Ask(ctx context.Context, run Run, told Told) (exit int, err error)
	// Running returns the agents that work now.
	Running(ctx context.Context) ([]Running, error)
}

// A Run is a piece of work for an agent.
type Run struct {
	Harness harness.ID
	// Request is what the agent is asked. An agent that gets no tools works in an empty folder
	// that is made for it. Address, Sessions and Temporary are filled in by the place.
	harness.Request

	Name string // by which a person finds the agent among those that work
	Task string // that the agent works on; empty for another kind of work
	// Env has variables for the program. They win over those of the settings.
	Env map[string]string
	// Settings are tried in the place of those that the place has. nil stands for its own.
	Settings map[string]string
}

// Told gets what happens in a run, as it happens. All but Agent can be left out.
type Told struct {
	// Agent is told of each thing that the agent says or does, and knows afterwards what came of it.
	// It is one for the harness of the run.
	Agent *harness.Listener
	// Began is called before anything else is told, once there is an agent that works: until then
	// the run can wait for others to end. stop asks the agent to end, gives it a moment to put its
	// things away, and does not wait for it. It can be called at any time, and more than once.
	Began func(stop func())
	// Stdout and Stderr get what the program prints, as it comes, and each from a goroutine of its own.
	Stdout, Stderr io.Writer
}

// Running is an agent that works now.
type Running struct {
	Name string // of its run
	Task string // of its run
}

// NotStarted is why no agent has done a run.
type NotStarted struct{ Err error }

func (n *NotStarted) Error() string { return n.Err.Error() }

func (n *NotStarted) Unwrap() error { return n.Err }
