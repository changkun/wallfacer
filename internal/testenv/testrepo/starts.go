// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package testrepo

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Starts returns the commands of git that something starts, those that git starts itself
// included. The test cannot be parallel.
func Starts(t *testing.T, do func(t *testing.T)) (commands []string) {
	t.Helper()
	trace := filepath.Join(t.TempDir(), "trace")
	t.Run("traced", func(t *testing.T) {
		t.Setenv("GIT_TRACE2_EVENT", trace)
		do(t)
	})
	said, err := os.ReadFile(trace)
	if err != nil && !errors.Is(err, fs.ErrNotExist) { // nothing was started
		t.Fatal(err)
	}
	for line := range strings.Lines(string(said)) {
		if _, name, ok := strings.Cut(line, `"event":"cmd_name"`); ok {
			_, name, _ = strings.Cut(name, `"name":"`)
			name, _, _ = strings.Cut(name, `"`)
			commands = append(commands, name)
		}
	}
	return commands
}
