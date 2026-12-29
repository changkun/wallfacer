// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/spec/spectest"
)

// TestHomeOf looks for the place of a new spec in workspaces of two folders, "app" and
// "server". What each has is a list of specs with their status, and of empty directories.
func TestHomeOf(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		has   map[string]string
		track string
		want  string
	}{
		"nothing is there":            {want: "app/specs/default"},
		"most open specs":             {has: map[string]string{"app/specs/ui/a.md": "drafted", "app/specs/ui/b.md": "stale", "app/specs/api/a.md": "drafted", "app/specs/api/b.md": "complete", "app/specs/api/c.md": "complete"}, want: "app/specs/ui"},
		"the other folder":            {has: map[string]string{"app/specs/ui/a.md": "complete", "app/specs/ui/b.md": "complete", "server/specs/api/a.md": "drafted"}, want: "server/specs/api"},
		"only finished specs":         {has: map[string]string{"app/specs/api/a.md": "complete", "app/specs/.archive/ui/a.md": "archived", "app/specs/.archive/ui/b.md": "archived"}, want: "app/specs/ui"},
		"an empty directory":          {has: map[string]string{"app/specs/design/": "", "app/specs/README.md": ""}, want: "app/specs/design"},
		"as many in both":             {has: map[string]string{"app/specs/ui/a.md": "drafted", "server/specs/api/a.md": "drafted"}, want: "app/specs/ui"},
		"specs without a directory":   {has: map[string]string{"app/specs/a.md": "drafted"}, want: "app/specs/default"},
		"a track that is named":       {has: map[string]string{"app/specs/ui/a.md": "drafted", "server/specs/api/a.md": "complete"}, track: "api", want: "server/specs/api"},
		"a new track that is named":   {has: map[string]string{"server/specs/api/a.md": "drafted"}, track: "ui", want: "server/specs/ui"},
		"a named track of no project": {track: "ui", want: "app/specs/ui"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			folders := []string{filepath.Join(root, "app"), filepath.Join(root, "server")}
			for path, status := range tc.has {
				folder, rest, _ := strings.Cut(path, "/")
				switch {
				case strings.HasSuffix(path, "/"):
					if err := os.MkdirAll(filepath.Join(root, path), 0o755); err != nil {
						t.Fatal(err)
					}
				case status == "":
					spectest.Write(t, filepath.Join(root, folder), rest, "Read me.\n")
				default:
					spectest.WriteSpec(t, filepath.Join(root, folder), strings.TrimPrefix(rest, "specs/"), status, "Text.", nil, nil)
				}
			}
			home := spec.HomeOf(spectest.In(folders...), tc.track)
			got, err := filepath.Rel(root, filepath.Join(home.Place.Dir, home.Track))
			if err != nil || filepath.ToSlash(got) != tc.want {
				t.Errorf("a new spec goes to %s, want %s", got, tc.want)
			}
		})
	}
}
