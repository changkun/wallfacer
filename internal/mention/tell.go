// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package mention

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// Standing tells an agent the state of a task and where its work is.
func Standing(t *store.Task) string {
	var said strings.Builder
	said.WriteString(string(t.Status))
	where := t.CommitHashes
	if len(where) == 0 {
		where = t.WorktreePaths
	}
	for _, folder := range slices.Sorted(maps.Keys(where)) {
		if len(t.CommitHashes) > 0 {
			fmt.Fprintf(&said, ", merged in %s as %s", folder, where[folder])
		} else if dir := where[folder]; workcopy.At(dir) == dir {
			fmt.Fprintf(&said, ", works in %s", dir)
		}
	}
	return said.String()
}
