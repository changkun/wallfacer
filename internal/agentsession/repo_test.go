// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// writeSpec creates a file below specs/.
func writeSpec(t *testing.T, ws, name, content string) {
	t.Helper()
	spectest.Write(t, ws, "specs/"+name, content)
}

// headSubjects returns the subjects of the commits, newest first.
func headSubjects(t *testing.T, ws string) []string {
	t.Helper()
	return strings.Split(testrepo.Git(t, ws, "log", "--format=%s"), "\n")
}

func readStatus(t *testing.T, ws, path string) spec.Status {
	t.Helper()
	s, err := spec.ParseFile(filepath.Join(ws, filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	return s.Status
}
