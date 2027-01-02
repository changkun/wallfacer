// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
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
			path, refused := b.pathWithin(p, folder)
			if refused != nil {
				continue
			}
			if resolved := path.Real(); !seen[resolved] {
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

// FolderChanges returns what tells which folders are not as they were at the last call, of the
// workspace and of those that open names, see [Board.ValidatedExpandedDirs]. The folders are read
// again each time, so a workspace that this user can no longer see is not named.
func (b *Board) FolderChanges(open string) (changed func() []string) {
	last := map[string]string{}
	return func() []string {
		now := map[string]string{}
		var changed []string
		for _, folder := range slices.Concat(b.Folders(), b.ValidatedExpandedDirs(open)) {
			if _, seen := now[folder]; seen {
				continue
			}
			now[folder] = folderFingerprint(b.place.Files(folder))
			if now[folder] != last[folder] {
				changed = append(changed, folder)
			}
		}
		last = now
		return changed
	}
}

// folderFingerprint stands for the names, sizes and times of what is in a
// folder. It is empty for one that cannot be read.
func folderFingerprint(in fs.FS) string {
	entries, err := fs.ReadDir(in, ".")
	if err != nil {
		return ""
	}
	hash := sha256.New()
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			continue // it was deleted since the folder was read
		}
		_, _ = fmt.Fprintf(hash, "%s:%v:%d:%d;", e.Name(), e.IsDir(), info.Size(), info.ModTime().UnixNano())
	}
	return string(hash.Sum(nil))
}
