// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitblame_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/gitblame"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// name is one that git could read as a pattern or an option.
var name = "-:(x) a.txt"

func init() {
	if runtime.GOOS == "windows" { // where no name has a colon
		name = "-[x] a.txt"
	}
}

func write(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// commit commits all of dir as somebody and returns the hash.
func commit(t *testing.T, dir, author, date, subject string) string {
	t.Helper()
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-q", "-m", subject, "--author", author, "--date", date}, {"rev-parse", "HEAD"}} {
		out, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		if args[0] == "rev-parse" {
			return strings.TrimSpace(string(out))
		}
	}
	return ""
}

func TestOf(t *testing.T) {
	dir := testrepo.New(t, "other.txt", "x\n")
	write(t, dir, "one\ntwo\n\nauthor four\nfive")
	first := commit(t, dir, "Ada L <ada@example.com>", "2026-12-01T10:00:00+02:00", "a: begin\n\nMore about it.")
	write(t, dir, "one\nTWO\n\nauthor four\nfive")
	second := commit(t, dir, "Bob <bob@example.com>", "2026-12-02T10:00:00Z", "b: shout")
	write(t, dir, "one\nTWO\n\nauthor four\nfive\nsix\n")

	commits := []gitblame.Commit{
		{Hash: first, Author: "Ada L", Email: "ada@example.com", At: time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC), Subject: "a: begin"},
		{Hash: second, Author: "Bob", Email: "bob@example.com", At: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC), Subject: "b: shout"},
	}
	for what, tt := range map[string]struct {
		more []string
		want gitblame.Blame
	}{
		// The fifth line had no end when it was committed.
		"as it is now": {want: gitblame.Blame{Commits: commits, Lines: []gitblame.Lines{
			{From: 1, To: 1, Commit: 0}, {From: 2, To: 2, Commit: 1}, {From: 3, To: 4, Commit: 0}, {From: 5, To: 6, Commit: gitblame.NotCommitted},
		}}},
		"as it was":  {more: []string{first}, want: gitblame.Blame{Commits: commits[:1], Lines: []gitblame.Lines{{From: 1, To: 5, Commit: 0}}}},
		"some lines": {more: []string{"-L", "3,4"}, want: gitblame.Blame{Commits: commits[:1], Lines: []gitblame.Lines{{From: 3, To: 4, Commit: 0}}}},
	} {
		got, err := gitblame.Of(t.Context(), dir, name, tt.more...)
		if err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: %+v (%v), want %+v", what, got, err, tt.want)
		}
	}
}

func TestOf_WhatGitDoesNotKnow(t *testing.T) {
	repo := testrepo.New(t, "a.txt", "x\n")
	write(t, repo, "new\n")
	for what, dir := range map[string]string{"a file that is not tracked": repo, "a folder without git": t.TempDir()} {
		if got, err := gitblame.Of(t.Context(), dir, name); err == nil {
			t.Errorf("%s has the blame %+v", what, got)
		}
	}
}
