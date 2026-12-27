// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package gitpatch has git write patches that a program can read. What git writes otherwise
// follows the settings of the person: colors, programs of their own that show changes or turn
// files into text, and what stands before the names of the files.
package gitpatch

import "slices"

// Args are the arguments for "git diff" or "git show" to write a patch in the form that git
// has without any settings.
func Args(command string, more ...string) []string {
	return slices.Concat([]string{command, "--no-color", "--no-ext-diff", "--no-textconv", "--submodule=short", "--src-prefix=a/", "--dst-prefix=b/"}, more)
}
