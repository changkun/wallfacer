// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package main

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"testing"
)

// workflowRef matches a GitHub Actions workflow named in a URL, as a status
// badge and its link do: .../actions/workflows/<file>. GitHub answers 404 for
// a file the default branch no longer holds, so the badge renders as a broken
// image.
var workflowRef = regexp.MustCompile(`actions/workflows/([A-Za-z0-9._-]+\.ya?ml)`)

func TestReadmeNamesOnlyWorkflowsThatExist(t *testing.T) {
	_, source, _, _ := runtime.Caller(0)
	root := filepath.Dir(source)
	readme, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	refs := workflowRef.FindAllSubmatch(readme, -1)
	if len(refs) == 0 {
		t.Fatal("README.md names no workflow; the status badge is gone or the pattern no longer matches it")
	}
	for _, ref := range refs {
		name := string(ref[1])
		if _, err := os.Stat(filepath.Join(root, ".github", "workflows", name)); err != nil {
			t.Errorf("README.md links to the workflow %s, which .github/workflows does not hold: %v", name, err)
		}
	}
}
