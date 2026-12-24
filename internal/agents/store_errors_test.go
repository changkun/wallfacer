// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agents

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestEdge_LoadUserAgentsNamesTheBadFile checks that a file that cannot become
// a role fails the whole load, that the error names the file and the reason,
// and that the merged registry reports the same error instead of leaving the
// file out.
func TestEdge_LoadUserAgentsNamesTheBadFile(t *testing.T) {
	cases := []struct {
		name, body, want string
	}{
		{"not YAML", "slug: [unclosed", "yaml:"},
		{"wrong type", "slug: some-agent\ntitle: T\nmultiturn: [1, 2]\n", "cannot unmarshal"},
		{"no slug", "title: Nameless\n", "slug is required"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "broken.yaml")
			if err := os.WriteFile(path, []byte(tc.body), 0o644); err != nil {
				t.Fatal(err)
			}
			roles, err := LoadUserAgents(dir)
			if err == nil {
				t.Fatalf("LoadUserAgents accepted the file: %v", roles)
			}
			if !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %q, want it to name %s and contain %q", err, path, tc.want)
			}
			reg, regErr := NewMergedRegistry(dir)
			if regErr == nil || regErr.Error() != err.Error() {
				t.Errorf("NewMergedRegistry error = %v, want %v", regErr, err)
			}
			if reg != nil {
				t.Error("NewMergedRegistry returned a registry beside its error")
			}
		})
	}
}

// TestEdge_LoadUserAgentsReportsAnUnreadableDirectory checks that a path that
// exists but is no directory is an error, unlike a directory that is missing.
func TestEdge_LoadUserAgentsReportsAnUnreadableDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows reports a file read as a directory as a missing path")
	}
	file := filepath.Join(t.TempDir(), "agents")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if roles, err := LoadUserAgents(file); err == nil {
		t.Fatalf("LoadUserAgents(%s) = %v, want an error", file, roles)
	}
}

// TestEdge_WriteUserAgentRefusals checks that a role with an unusable slug and
// a directory that cannot be created are refused, and that nothing is written.
func TestEdge_WriteUserAgentRefusals(t *testing.T) {
	t.Run("invalid slug", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "agents")
		err := WriteUserAgent(dir, Role{Slug: "../escape", Title: "T"})
		if err == nil || !strings.Contains(err.Error(), `invalid slug "../escape"`) {
			t.Fatalf("error = %v, want the slug refused", err)
		}
		if _, statErr := os.Stat(dir); !os.IsNotExist(statErr) {
			t.Errorf("the directory was created for a refused role: %v", statErr)
		}
	})
	t.Run("directory under a file", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		err := WriteUserAgent(filepath.Join(file, "agents"), Role{Slug: "fine-slug", Title: "T"})
		if err == nil || !strings.Contains(err.Error(), "mkdir") {
			t.Fatalf("error = %v, want the mkdir failure", err)
		}
	})
	t.Run("target is a directory", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "fine-slug.yaml")
		if err := os.MkdirAll(filepath.Join(target, "kept"), 0o755); err != nil {
			t.Fatal(err)
		}
		err := WriteUserAgent(dir, Role{Slug: "fine-slug", Title: "T"})
		if err == nil || !strings.Contains(err.Error(), "write "+target) {
			t.Fatalf("error = %v, want the write failure naming %s", err, target)
		}
	})
}
