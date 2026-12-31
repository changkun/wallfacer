// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"slices"
	"strings"
)

// maxExpandedDirs bounds how many client-supplied expanded directories the
// stream will fingerprint each tick, so a client cannot drive unbounded stat
// load.
const maxExpandedDirs = 256

// ValidatedExpandedDirs parses the comma-separated absolute directory paths the
// explorer client reports as expanded and returns those that resolve inside a
// folder whose files can be opened, de-duplicated and capped at maxExpandedDirs.
// Paths that escape all of them (or no longer exist) are dropped;
// their parent root or expanded ancestor still catches structural changes.
func (b *Board) ValidatedExpandedDirs(raw string) []string {
	if raw == "" {
		return nil
	}
	folders := slices.Concat(b.Folders(), []string{b.Pages().Dir()})
	seen := make(map[string]bool)
	var out []string
	for p := range strings.SplitSeq(raw, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		for _, folder := range folders {
			resolved, err := isWithinWorkspace(p, folder)
			if err != nil {
				continue
			}
			if !seen[resolved] {
				seen[resolved] = true
				out = append(out, resolved)
			}
			break
		}
		if len(out) >= maxExpandedDirs {
			break
		}
	}
	return out
}
