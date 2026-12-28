// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package procgroup

// A Mark tells a process from a later one that got the same id. It can be written into a
// file, for a program that is started when this one is gone.
type Mark struct {
	PID     int    `json:"pid"`
	Session int    `json:"session"`
	Started uint64 `json:"started"`       // in the unit of the system
	Boot    string `json:"boot,omitzero"` // which start of the system Started counts from, where it does
}
