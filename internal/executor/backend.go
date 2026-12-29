// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package executor

import (
	"context"
	"io"
)

// Backend starts agents and lists the ones that run.
type Backend interface {
	// Launch starts an agent and returns a handle to watch and stop it.
	Launch(ctx context.Context, spec Spec) (Handle, error)
	// List describes the agents that run.
	List(ctx context.Context) ([]Process, error)
}

// Handle is a running agent.
type Handle interface {
	// Stdout returns a reader for the agent's stdout stream.
	Stdout() io.ReadCloser
	// Stderr returns a reader for the agent's stderr stream.
	Stderr() io.ReadCloser
	// Wait blocks until the agent exits and returns its exit code.
	Wait() (exitCode int, err error)
	// Kill forcibly stops the agent.
	Kill() error
	// Name returns the name of the process.
	Name() string
}

// Process describes a running agent.
type Process struct {
	Name   string `json:"name"`    // full name (e.g. wallfacer-<slug>-<uuid8>)
	TaskID string `json:"task_id"` // task UUID from label, empty if it works on no task
}
