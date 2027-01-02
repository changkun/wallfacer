// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestIsLeaf checks that only a folder with specs in it makes a spec a parent.
func TestIsLeaf(t *testing.T) {
	for name, tc := range map[string]struct {
		below string // in the folder of the spec: a file, "" for none, "/" for the empty folder
		want  bool
	}{
		"no folder":            {"", true},
		"an empty folder":      {"/", true},
		"a spec in the folder": {"child.md", false},
		"another kind of file": {"notes.txt", true},
	} {
		t.Run(name, func(t *testing.T) {
			spec := filepath.Join(t.TempDir(), "spec.md")
			files := []string{spec}
			if tc.below != "" {
				folder := strings.TrimSuffix(spec, ".md")
				if err := os.Mkdir(folder, 0o755); err != nil {
					t.Fatal(err)
				}
				if tc.below != "/" {
					files = append(files, filepath.Join(folder, tc.below))
				}
			}
			for _, file := range files {
				if err := os.WriteFile(file, []byte("---\ntitle: X\n---\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if got := (File{Place: in(filepath.Dir(spec)), Abs: spec}).isLeaf(); got != tc.want {
				t.Errorf("leaf = %v, want %v", got, tc.want)
			}
		})
	}
}
