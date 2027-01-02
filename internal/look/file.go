// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package look

import "slices"

// A File is a change to one file that a person looks at before it lands.
//
//ts:export LookFile
type File struct {
	Folder string `json:"folder"`
	Path   string `json:"path"` // in the repository
	// Print tells this change from any other to the file. It stays the same while the
	// work is only put on other commits.
	Print string `json:"print"`
}

// Missing returns those of the changes now that are not among seen, so that somebody
// still has to look at them.
func Missing(now, seen []File) []File {
	return slices.DeleteFunc(slices.Clone(now), func(f File) bool { return slices.Contains(seen, f) })
}
