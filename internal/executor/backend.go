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

// WorkerStatsInfo is a part of the answer of the runtime endpoint. Agents have
// no workers, so it is always zero.
type WorkerStatsInfo struct {
	Enabled       bool                       `json:"enabled"`
	ActiveWorkers int                        `json:"active_workers"`
	Creates       uint64                     `json:"creates"`
	Execs         uint64                     `json:"execs"`
	Fallbacks     uint64                     `json:"fallbacks"`
	ByActivity    map[string]ActivityCounter `json:"by_activity,omitempty"`
}

// ActivityCounter holds per-activity create/exec counts.
type ActivityCounter struct {
	Creates uint64 `json:"creates"`
	Execs   uint64 `json:"execs"`
}

// Process describes a running agent. The debug endpoint answers with it.
type Process struct {
	ID     string `json:"id"`      // short name
	Name   string `json:"name"`    // full name (e.g. wallfacer-<slug>-<uuid8>)
	TaskID string `json:"task_id"` // task UUID from label, empty if it works on no task
	Image  string `json:"image"`   // image name
	State  string `json:"state"`   // running | exited | paused | …
	Status string `json:"status"`  // human-readable status (e.g. "Up 5 minutes")
}
