// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import "strings"

// isLeaf reports whether the spec has no child specs in a corresponding
// subdirectory. A spec at "specs/local/foo.md" is non-leaf if
// "specs/local/foo/" exists and contains at least one .md file.
func (f File) isLeaf() bool {
	entries, err := f.held().ReadDir(f.InGit(strings.TrimSuffix(f.at(), ".md")))
	if err != nil {
		return true // no subdirectory → leaf
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") {
			return false // has child spec files → non-leaf
		}
	}
	return true // subdirectory exists but has no .md files → leaf
}
