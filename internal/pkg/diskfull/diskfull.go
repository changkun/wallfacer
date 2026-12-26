// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package diskfull tells a write that failed for want of space from any other. A person can do
// something about the first one, so it has a sentence of its own.
package diskfull

import "errors"

// Is reports whether nothing more fits on the disk, or in the share of the person.
func Is(err error) bool {
	for _, full := range reasons {
		if errors.Is(err, full) {
			return true
		}
	}
	return false
}
