// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package spectest builds repositories with specs for tests.
package spectest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Validated is a spec that can be dispatched.
const Validated = `---
title: Test Spec
status: validated
depends_on: []
affects:
  - internal/test/
effort: small
created: 2026-01-01
updated: 2026-01-01
author: test
dispatched_task_id: null
---

# Test Spec

Implement something useful.
`

// Repo returns a git repository with one commit.
func Repo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	Git(t, dir, "init", "-b", "main")
	Git(t, dir, "config", "user.email", "test@example.com")
	Git(t, dir, "config", "user.name", "Test User")
	Git(t, dir, "config", "commit.gpgsign", "false")
	// With the default of Git for Windows, a file comes back from the stash
	// with other line endings than the test wrote.
	Git(t, dir, "config", "core.autocrlf", "false")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("init\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	Git(t, dir, "add", "README.md")
	Git(t, dir, "commit", "-m", "init")
	return dir
}

// Git runs git in dir and returns its trimmed output.
func Git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// Write creates a file below the folder ws.
func Write(t *testing.T, ws, path, content string) {
	t.Helper()
	abs := filepath.Join(ws, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Read returns the content of a file below the folder ws.
func Read(t *testing.T, ws, path string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(ws, filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// WriteSpec creates the spec name below ws/specs with the given header.
func WriteSpec(t *testing.T, ws, name, status, body string, dependsOn, affects []string) {
	t.Helper()
	list := func(items []string) string {
		if len(items) == 0 {
			return " []\n"
		}
		return "\n  - " + strings.Join(items, "\n  - ") + "\n"
	}
	Write(t, ws, "specs/"+name, "---\ntitle: "+name+"\nstatus: "+status+
		"\ndepends_on:"+list(dependsOn)+"affects:"+list(affects)+
		"effort: small\ncreated: 2026-01-01\nupdated: 2026-01-02\nauthor: test\n---\n\n"+
		"# "+name+"\n\n"+body+"\n")
}
