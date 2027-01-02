// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build unix

package computer_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// An older git lists a tag on another tag with that one, and not with the commit below both.
func TestRepository_TagsOfAnOlderGit(t *testing.T) {
	folder := testrepo.New(t, "a.txt", "a\n")
	git(t, folder, "tag", "-a", "-m", "with a text", "v1")
	git(t, folder, "tag", "-a", "-m", "on a tag", "v2", "v1")
	newer, err := exec.LookPath("git")
	must(t, err)
	older := t.TempDir()
	must(t, os.WriteFile(filepath.Join(older, "git"), []byte(`#!/bin/sh
case "$*" in
*for-each-ref*) printf 'v2\000%s\000%s\000tag\000%s\n' "$("$NEWER_GIT" rev-parse v2)" "$("$NEWER_GIT" rev-parse v1)" 1700000000 ;;
*) exec "$NEWER_GIT" "$@" ;;
esac
`), 0o755))
	t.Setenv("NEWER_GIT", newer)
	t.Setenv("PATH", older+string(os.PathListSeparator)+os.Getenv("PATH"))

	tags, err := computer.New().Repository(folder).Tags(t.Context(), "")
	if want := testrepo.Tip(t, folder, "HEAD"); err != nil || len(tags) != 1 || tags[0].Commit != want {
		t.Errorf("the tags are %+v (%v), not one at %s", tags, err, want)
	}
}
