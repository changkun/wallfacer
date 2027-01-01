// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import "testing"

// TestIsBranchName refuses what git would not take for the name of a branch, above all what begins
// like an option.
func TestIsBranchName(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"main", "feature/x", "task/1234", "release-1.2", "a"} {
		if !isBranchName(name) {
			t.Errorf("%q is refused", name)
		}
	}
	for _, name := range []string{"", "-f", "--orphan", "-", "a..b", "with space", "tab\tname", "new\nline"} {
		if isBranchName(name) {
			t.Errorf("%q is taken", name)
		}
	}
}
