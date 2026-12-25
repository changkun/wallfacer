// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package executor starts the processes of agents.
//
// [Backend] starts one and [Handle] watches it and stops it. [HostBackend], the
// only backend, runs the agent CLIs that are installed on the machine.
// [ContainerSpec] describes a process: its environment, its folder and its
// arguments. The name is older than the host backend.
package executor
