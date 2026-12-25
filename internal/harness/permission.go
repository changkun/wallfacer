// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

// Permission scopes what a harness is allowed to do within the cwd.
// Each harness maps it onto its native permission knob — see the
// per-harness documentation for the exact translation.
type Permission int

// Permission values.
const (
	PermissionReadOnly Permission = iota
	PermissionEdit
	PermissionFull
)
