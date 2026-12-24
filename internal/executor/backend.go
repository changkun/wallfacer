// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package executor

import (
	"context"
	"io"
)

// Backend launches and lists sandbox containers.
type Backend interface {
	// Launch starts a new sandbox container from the given spec and returns
	// a handle for interacting with it.
	Launch(ctx context.Context, spec ContainerSpec) (Handle, error)
	// List returns info about all running wallfacer containers.
	List(ctx context.Context) ([]ContainerInfo, error)
}

// Handle is a stateful reference to a running sandbox container.
type Handle interface {
	// Stdout returns a reader for the container's stdout stream.
	Stdout() io.ReadCloser
	// Stderr returns a reader for the container's stderr stream.
	Stderr() io.ReadCloser
	// Wait blocks until the container exits and returns its exit code.
	Wait() (exitCode int, err error)
	// Kill forcibly stops the container.
	Kill() error
	// Name returns the container name.
	Name() string
}

// WorkerStatsInfo is the legacy worker-stats response shape, retained as
// the JSON contract for the runtime endpoint. Always zero under the host
// backend.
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

// ContainerInfo holds runtime metadata about a container, used by List()
// and the container monitor UI.
type ContainerInfo struct {
	ID     string `json:"id"`      // short container ID
	Name   string `json:"name"`    // full container name (e.g. wallfacer-<slug>-<uuid8>)
	TaskID string `json:"task_id"` // task UUID from label, empty if not a task container
	Image  string `json:"image"`   // image name
	State  string `json:"state"`   // running | exited | paused | …
	Status string `json:"status"`  // human-readable status (e.g. "Up 5 minutes")
}
