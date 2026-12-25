// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/spec/spectest"
)

// The repositories of these tests are built by spectest.
var (
	initGitTestRepo = spectest.Repo
	gitOutput       = spectest.Git
	writeTestSpec   = spectest.Write
	writeFanoutSpec = spectest.WriteSpec
)

const testSpecValidated = spectest.Validated

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	spectest.Git(t, dir, args...)
}

// writeSpec creates a file below specs/.
func writeSpec(t *testing.T, ws, name, content string) {
	t.Helper()
	spectest.Write(t, ws, "specs/"+name, content)
}

func readSpecStatus(t *testing.T, ws, relPath string) string {
	t.Helper()
	s, err := spec.ParseFile(filepath.Join(ws, relPath))
	if err != nil {
		t.Fatalf("parse %s: %v", relPath, err)
	}
	return string(s.Status)
}

// dirtySpecs returns the specs that differ from HEAD.
func dirtySpecs(t *testing.T, ws string) []string {
	t.Helper()
	return strings.Fields(gitOutput(t, ws, "ls-files", "--others", "--modified", "--", "specs"))
}

// gitLogSubjects returns commit subjects reachable from HEAD, newest first.
func gitLogSubjects(t *testing.T, dir string) []string {
	t.Helper()
	cmd := exec.Command("git", "-C", dir, "log", "--format=%s")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git log: %v", err)
	}
	s := strings.TrimSpace(string(out))
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// gitHeadMessage returns the full commit message (subject + body) at HEAD.
func gitHeadMessage(t *testing.T, dir string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "log", "-1", "--format=%B").Output()
	if err != nil {
		t.Fatalf("git log -1 --format=%%B: %v", err)
	}
	return strings.TrimRight(string(out), "\n")
}
