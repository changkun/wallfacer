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

// TestEdge_BrokenAgentFile puts a file that cannot become a role beside a sound
// one. The sound one works, and the registry names the broken file and what is
// wrong with it.
func TestEdge_BrokenAgentFile(t *testing.T) {
	cases := []struct {
		name, body, want string
	}{
		{"not YAML", "slug: [unclosed", "yaml:"},
		{"wrong type", "slug: some-agent\ntitle: T\nmultiturn: [1, 2]\n", "cannot unmarshal"},
		{"no slug", "title: Nameless\n", "slug is required"},
		{"no title", "slug: some-agent\n", "title is required"},
		{"invalid slug", "slug: Bad_Slug\ntitle: Bad\n", "kebab-case"},
		{"built-in slug", "slug: impl\ntitle: Shadowed\n", "built in"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "broken.yaml")
			for name, body := range map[string]string{path: tc.body, filepath.Join(dir, "sound.yaml"): "slug: sound\ntitle: Sound\n"} {
				if err := os.WriteFile(name, []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			reg, err := NewMergedRegistry(dir)
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := reg.Get("sound"); !ok || len(reg.List()) != len(BuiltinAgents)+1 {
				t.Errorf("registry = %+v, want the built-in agents and the sound one", reg.List())
			}
			if role, _ := reg.Get("impl"); role.Title == "Shadowed" {
				t.Error("a file replaced a built-in agent")
			}
			problems := reg.Problems()
			if len(problems) != 1 || problems[0].Path != path || !strings.Contains(problems[0].Err.Error(), tc.want) {
				t.Errorf("problems = %v, want %q for %s", problems, tc.want, path)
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
	if roles, _, err := LoadUserAgents(file); err == nil {
		t.Fatalf("LoadUserAgents(%s) = %v, want an error", file, roles)
	}
	if reg, err := NewMergedRegistry(file); err == nil || reg != nil {
		t.Errorf("NewMergedRegistry(%s) = %v, %v; want only an error", file, reg, err)
	}
}

// TestEdge_WriteUserAgentRefusals checks that a role with an unusable slug is
// refused, and that nothing is written.
func TestEdge_WriteUserAgentRefusals(t *testing.T) {
	t.Run("invalid slug", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "agents")
		err := WriteUserAgent(dir, Role{Slug: "../escape", Title: "T"})
		if err == nil || !strings.Contains(err.Error(), `slug "../escape"`) {
			t.Fatalf("error = %v, want the slug refused", err)
		}
		if _, statErr := os.Stat(dir); !os.IsNotExist(statErr) {
			t.Errorf("the directory was created for a refused role: %v", statErr)
		}
	})
}
