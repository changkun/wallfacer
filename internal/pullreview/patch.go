// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package pullreview

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/gitpatch"
)

// fileChange is the change to one file.
type fileChange struct {
	path string // as the change leaves it
	// numbered is the change with the number that each line has in the new file, so that an
	// agent need not count.
	numbered string
}

// split returns the changes in a patch of git, file by file.
func split(patch string) []fileChange {
	files := gitpatch.Files(patch)
	changes := make([]fileChange, len(files))
	for i, f := range files {
		changes[i] = fileChange{path: f.Path, numbered: number(f)}
	}
	return changes
}

func number(f gitpatch.File) string {
	var lines []string
	for _, line := range f.Head {
		if worthKnowing(line) {
			lines = append(lines, line)
		}
	}
	for _, hunk := range f.Hunks {
		lines = append(lines, hunk.Head)
		next := hunk.New
		for _, line := range hunk.Lines {
			no := ""
			if !strings.HasPrefix(line, "-") && !strings.HasPrefix(line, `\`) {
				no = strconv.Itoa(next)
				next++
			}
			lines = append(lines, fmt.Sprintf("%6s %s", no, line))
		}
	}
	return strings.Join(lines, "\n")
}

// worthKnowing reports whether an agent has to know a line before the first hunk of a file.
func worthKnowing(line string) bool {
	return slices.ContainsFunc([]string{"new file", "deleted file", "old mode", "new mode", "rename from ", "Binary files "}, func(said string) bool {
		return strings.HasPrefix(line, said)
	})
}
