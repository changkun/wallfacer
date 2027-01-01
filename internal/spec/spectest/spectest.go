// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package spectest builds repositories with specs for tests.
package spectest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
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

// At returns the place of specs that are in a folder of a workspace folder on this computer.
func At(folder, dir string) spec.Place { return spec.In(computer.New(), folder, dir) }

// In returns the places of folders that have their specs where most do.
func In(folders ...string) []spec.Place {
	places := make([]spec.Place, len(folders))
	for i, folder := range folders {
		places[i] = At(folder, spec.Usual)
	}
	return places
}

// Repo returns a git repository with one commit.
func Repo(t *testing.T) string {
	t.Helper()
	return testrepo.New(t, "README.md", "init\n")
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
	must(t, os.MkdirAll(filepath.Dir(abs), 0o755))
	must(t, os.WriteFile(abs, []byte(content), 0o644))
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Read returns the content of a file below the folder ws.
func Read(t *testing.T, ws, path string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(ws, filepath.FromSlash(path)))
	must(t, err)
	return string(content)
}

// Parse returns the spec in a file below the folder ws.
func Parse(t *testing.T, ws, path string) *spec.Spec {
	t.Helper()
	s, err := spec.ParseFile(filepath.Join(ws, filepath.FromSlash(path)))
	must(t, err)
	return s
}

// Status returns the status of a spec of the folder ws, which can have been archived since it was
// at path.
func Status(t *testing.T, ws, path string) spec.Status {
	t.Helper()
	f, found := spec.Find(In(ws), path)
	if !found {
		t.Fatalf("spec %q not found in %s", path, ws)
	}
	s, err := f.Read()
	must(t, err)
	return s.Status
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

// Roadmap returns an index of specs, which has a row for each path and the status that follows it.
func Roadmap(pathsAndCells ...string) string {
	var b strings.Builder
	b.WriteString("# Specs\n\n| Spec | Status | Delivers |\n|---|---|---|\n")
	for i := 0; i < len(pathsAndCells); i += 2 {
		path := strings.TrimPrefix(pathsAndCells[i], "specs/")
		fmt.Fprintf(&b, "| [%s](%s) | %s | Drafted |\n", path, path, pathsAndCells[i+1])
	}
	return b.String()
}
