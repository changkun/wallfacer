// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import "errors"

func init() {
	Register(&toposHarness{})
}

// ErrInProcess is returned by the Launch of an in-process harness to signal that
// it has no subprocess argv: the caller must drive it through the in-process
// execution seam (the runner's agent-graph path) rather than the executor.
var ErrInProcess = errors.New("harness: in-process harness has no argv; drive it through the in-process seam")

// InProcess reports whether id names a harness that runs in-process rather than
// as a subprocess. The runner consults this to choose the in-process execution
// path over Launch and the executor.
func InProcess(id ID) bool {
	h, ok := Lookup(id)
	return ok && h.Program().Command == ""
}

// ToposCredentialRequired is the one user-facing sentence for an in-process run
// that has no model credential. The runner stores it as the result of the task
// it refuses, and the harness selector reports it as the reason Topos is
// unusable, so both surfaces say the same thing.
const ToposCredentialRequired = "The topos harness requires a model credential: set ANTHROPIC_API_KEY under Settings > Harness."

// toposHarness is the native, in-process latere.ai harness. It is a registry
// citizen so the config/UI selector, default resolution, and per-task pinning
// treat it uniformly with the CLI harnesses; its actual execution is handled
// in-process by the runner via internal/agentgraph, not by the executor.
type toposHarness struct{}

// ID returns the Topos identifier.
func (toposHarness) ID() ID { return Topos }

// Launch returns ErrInProcess: Topos runs in-process and has no CLI argv.
// Callers must detect an in-process harness (see InProcess) and route it
// through the agent-graph seam instead of the subprocess executor.
func (toposHarness) Launch(Request) (Command, error) {
	return Command{}, ErrInProcess
}

// ParseEvent is unused for an in-process harness (events are mapped directly
// from the topos observer in the runner, not parsed from NDJSON stdout). It
// returns KindUnknown so any accidental subprocess-path call records rather
// than crashes, mirroring the contract the CLI harnesses follow on schema drift.
func (toposHarness) ParseEvent([]byte) (Event, error) {
	return Event{Kind: KindUnknown}, nil
}

// Program implements [Harness].
func (toposHarness) Program() Program { return Program{Name: "Topos"} }

// Can implements [Harness]: a run in the server cannot be continued. It has the tools that
// this program gives it, and gets none for a prompt.
func (toposHarness) Can() Abilities { return Abilities{Toolless: true} }
