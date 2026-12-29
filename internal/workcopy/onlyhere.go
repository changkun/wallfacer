// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workcopy

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// byHand are the names of files that git often ignores and that no command writes again:
// settings of one computer, keys, and databases.
var byHand = []string{
	".env", ".env.*", "*.env", "*.local", "*.local.*",
	"*.key", "*.pem", "*.p12", "*.pfx",
	"*.db", "*.sqlite", "*.sqlite3",
}

// OnlyHere returns the files of a copy that git ignores, that somebody seems to have made, and
// that are not the same in the person's folder. [Copy.PutAway] loses what git ignores: most of
// it is installed or built again, and these are not. It looks at files on their own and at the
// first level of an ignored folder, because packages bring files of such names deeper inside.
func (c Copy) OnlyHere(ctx context.Context) ([]string, error) {
	out, err := git(ctx, c.Dir, "", "ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--directory")
	if err != nil {
		return nil, err
	}
	var ignored []string
	for name := range strings.SplitSeq(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		if !strings.HasSuffix(name, "/") {
			ignored = append(ignored, name)
			continue
		}
		inside, err := os.ReadDir(filepath.Join(c.Dir, filepath.FromSlash(name)))
		if err != nil {
			return nil, err
		}
		for _, entry := range inside {
			if entry.Type().IsRegular() {
				ignored = append(ignored, name+entry.Name())
			}
		}
	}
	slices.Sort(ignored) // git names what is in a folder of ignored files alone, and the folder too
	return slices.DeleteFunc(slices.Compact(ignored), func(name string) bool {
		return !isByHand(name) || c.sameInFolder(name)
	}), nil
}

func isByHand(name string) bool {
	return slices.ContainsFunc(byHand, func(pattern string) bool {
		ok, err := filepath.Match(pattern, filepath.Base(filepath.FromSlash(name)))
		return ok && err == nil
	})
}

// sameInFolder is whether the person's folder has a file with the same content, from which
// the one in the copy was made. A link to it counts too.
func (c Copy) sameInFolder(name string) bool {
	name = filepath.FromSlash(name)
	here, err := os.ReadFile(filepath.Join(c.Dir, name))
	if err != nil {
		return false
	}
	there, err := os.ReadFile(filepath.Join(c.Folder, name))
	return err == nil && bytes.Equal(here, there)
}
