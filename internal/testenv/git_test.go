// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package testenv

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A hook of git or a rebase that runs the tests names the repository of the developer to all
// that they start. RunIsolated has git forget it.
func TestEveryPackageThatRunsGitIsIsolated(t *testing.T) {
	runsGit := regexp.MustCompile(`cmdexec\.Git\(|testrepo\.\w+\(|exec\.Command(Context)?\([^)]*"git"`)
	isolated, runs := map[string]bool{}, map[string]string{}
	err := filepath.WalkDir("..", func(path string, _ fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, "_test.go") {
			return err
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		dir := filepath.Dir(path)
		if strings.Contains(string(source), "RunIsolated(m)") {
			isolated[dir] = true
		}
		if runsGit.Match(source) && !strings.Contains(string(source), "//go:build cursor_integration") { // that one needs the home of the developer
			runs[dir] = path
		}
		return nil
	})
	if err != nil || len(runs) == 0 {
		t.Fatalf("read the tests: %v, %d run git", err, len(runs))
	}
	for dir, path := range runs {
		if !isolated[dir] {
			t.Errorf("%s runs git, and its package has no TestMain with testenv.RunIsolated", path)
		}
	}
}
