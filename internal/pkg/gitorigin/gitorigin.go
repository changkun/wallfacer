// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package gitorigin tells whether a repository has a remote, which is always origin, and where it
// is. It does not reach it.
package gitorigin

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
	"latere.ai/x/wallfacer/internal/pkg/gitsettings"
)

// IsSet reports whether the repository in dir has a remote. The settings tell it where they are
// as git writes them, and git is asked about all others.
func IsSet(ctx context.Context, dir string) bool {
	if set, known := read(dir); known {
		return set
	}
	return address(dir).WithContext(ctx).Run() == nil
}

// Address returns where the remote of the repository in dir is, or "" when it has none. There is
// no context, because a caller who has gone meanwhile would hear that there is no remote.
//
//nolint:contextcheck // see above
func Address(dir string) string {
	set, known := read(dir)
	if known && !set {
		return ""
	}
	if list, err := gitsettings.Of(context.Background(), dir); known && err == nil {
		if all := list.All("remote.origin.url"); len(all) == 1 { // which one of several counts, git knows
			return inFull(list, all[0])
		}
	}
	at, _ := address(dir).Output() // it fails when there is none
	return at
}

// inFull returns an address as git uses it: a person can have settings that say what stands for the
// beginning of one. The longest beginning counts.
func inFull(list gitsettings.List, address string) string {
	full, longest := address, -1
	for _, s := range list {
		base, isBase := strings.CutPrefix(s.Name, "url.")
		base, stands := strings.CutSuffix(base, ".insteadof")
		if rest, begins := strings.CutPrefix(address, s.Value); isBase && stands && begins && len(s.Value) > longest {
			full, longest = base+rest, len(s.Value)
		}
	}
	return full
}

func address(dir string) *cmdexec.Cmd { return cmdexec.Git(dir, "remote", "get-url", "origin") }

// read is IsSet without git, as far as that goes.
func read(dir string) (set, known bool) {
	if repo, ok := gitfolder.Beside(dir); ok {
		return isSetIn(repo.Common)
	}
	return false, gitfolder.InNone(dir)
}

var (
	// written is a remote with an address, as git writes both.
	written = regexp.MustCompile(`(?m)^\[remote "origin"\]\n(?:\t[^\n]*\n)*?\turl = \S`)
	// elsewhere is all that can give a repository a remote in another way: a hand has written it, a
	// line goes on in the next one, or another file has it.
	elsewhere = regexp.MustCompile(`(?i)origin|\\\r?\n|include|worktreeconfig`)
)

// isSetIn is IsSet for the folder of a repository, as far as its own files tell.
func isSetIn(repo string) (set, known bool) {
	settings, err := os.ReadFile(filepath.Join(repo, "config"))
	if err != nil {
		return false, false
	}
	continued := bytes.Contains(settings, []byte("\\\n"))
	if !continued && written.Match(settings) {
		return true, true
	}
	return false, !elsewhere.Match(settings) && !hasFileOf(repo, "remotes") && !hasFileOf(repo, "branches")
}

// hasFileOf reports whether a repository has the remote in a file of its own, as git wrote them
// once and still reads them.
func hasFileOf(repo, folder string) bool {
	_, err := os.Lstat(filepath.Join(repo, folder, "origin"))
	return err == nil
}
