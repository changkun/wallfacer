// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

// Permission scopes what a harness is allowed to do within the cwd.
// Each harness maps it onto its native permission knob — see the
// per-harness documentation for the exact translation.
type Permission int

// Permission values.
const (
	// PermissionNone is for an agent that answers its prompt and does nothing else,
	// because the prompt has text of people who are not known. It switches off every
	// tool that the harness lets one switch off, see [Abilities], and hands
	// the prompt over as input of the process: such text can be longer than the
	// arguments of one, of which Linux takes 128 KiB.
	PermissionNone Permission = iota - 2
	// PermissionLook is PermissionNone for an agent whose folder was made for it, with files
	// that it has to read. It has the tools for that and, where the harness lets one choose,
	// no other: such a file can have text of people who are not known as well, and the
	// description of all tools would be longer than most of what it reads.
	PermissionLook
	PermissionReadOnly
	PermissionEdit
	PermissionFull
)
