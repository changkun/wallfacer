// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"os"
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/testenv"
)

// The tests commit into repositories of their own.
func TestMain(m *testing.M) { os.Exit(testenv.RunIsolated(m)) }

// in returns the place whose specs are in a directory.
func in(dir string) Place { return Place{Code: computer.New(), Dir: dir} }

// parseFile returns the spec in a file.
func parseFile(path string) (*Spec, error) {
	return in(filepath.Dir(path)).Parse(specsPrefix + filepath.Base(path))
}
