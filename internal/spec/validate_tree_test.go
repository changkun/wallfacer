// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"os"
	posixpath "path"
	"path/filepath"
	"slices"
	"testing"

	"latere.ai/x/wallfacer/internal/place/computer"
)

// buildTestTree creates a Tree from a map of path -> Spec for testing.
// Paths determine parent-child: "local/parent/child.md" is a child of
// "local/parent.md" if it exists. Insertion order is sorted so parents
// are added before children.
func buildTestTree(specs map[string]*Spec) *Tree {
	tree := newTree()

	// Sort paths so parents (shorter) come before children.
	paths := make([]string, 0, len(specs))
	for p := range specs {
		paths = append(paths, p)
	}
	slices.Sort(paths)

	for _, path := range paths {
		s := specs[path]
		s.Path = path
		s.Track = Track(path)
		dir := posixpath.Dir(path)
		parentPath := dir + ".md"
		if _, ok := tree.All[parentPath]; ok && parentPath != path {
			tree.Add(path, s, &parentPath)
		} else {
			tree.Add(path, s, nil)
		}
	}
	return tree
}

// TestValidateTree checks what the rules between specs find, and what they leave alone.
func TestValidateTree(t *testing.T) {
	spec := func(status Status, dependsOn ...string) *Spec {
		s := newTestSpec("")
		s.Status, s.DependsOn = status, dependsOn
		return s
	}
	sent := func() *Spec {
		s, task := spec(StatusValidated), "550e8400-e29b-41d4-a716-446655440000"
		s.DispatchedTaskID = &task
		return s
	}
	untitled := spec(StatusValidated)
	untitled.Title = ""
	for name, tc := range map[string]struct {
		specs map[string]*Spec
		want  []string
	}{
		"no specs": {nil, nil},
		"a dependency": {map[string]*Spec{
			"local/a.md": spec(StatusValidated),
			"local/b.md": spec(StatusValidated, "local/a.md"),
		}, nil},
		"a cycle of two": {map[string]*Spec{
			"local/a.md": spec(StatusValidated, "local/b.md"),
			"local/b.md": spec(StatusValidated, "local/a.md"),
		}, []string{"error dag-acyclic"}},
		"a cycle of three": {map[string]*Spec{
			"local/a.md": spec(StatusValidated, "local/b.md"),
			"local/b.md": spec(StatusValidated, "local/c.md"),
			"local/c.md": spec(StatusValidated, "local/a.md"),
		}, []string{"error dag-acyclic"}},
		"two ways to one spec are no cycle": {map[string]*Spec{
			"local/a.md": spec(StatusValidated, "local/b.md", "local/c.md"),
			"local/b.md": spec(StatusValidated, "local/d.md"),
			"local/c.md": spec(StatusValidated, "local/d.md"),
			"local/d.md": spec(StatusValidated),
		}, nil},
		"complete with an open child": {map[string]*Spec{
			"local/parent.md":       spec(StatusComplete),
			"local/parent/child.md": spec(StatusValidated),
		}, []string{"warning status-consistency"}},
		"archived with an open child": {map[string]*Spec{
			"local/parent.md":       spec(StatusArchived),
			"local/parent/child.md": spec(StatusValidated),
		}, nil},
		"validated and depends on a stale spec": {map[string]*Spec{
			"local/dep.md":       spec(StatusStale),
			"local/dependent.md": spec(StatusValidated, "local/dep.md"),
		}, []string{"warning stale-propagation"}},
		"archived and depends on a stale spec": {map[string]*Spec{
			"local/dep.md":       spec(StatusStale),
			"local/dependent.md": spec(StatusArchived, "local/dep.md"),
		}, nil},
		"depends on an archived spec": {map[string]*Spec{
			"local/archived.md": spec(StatusArchived),
			"local/live.md":     spec(StatusValidated, "local/archived.md"),
		}, []string{"warning dependency-is-archived"}},
		"archived and depends on a missing spec": {map[string]*Spec{
			"local/archived.md": spec(StatusArchived, "specs/nonexistent.md"),
		}, []string{"error depends-on-exist"}},
		"two specs with one task": {map[string]*Spec{
			"local/a.md": sent(),
			"local/b.md": sent(),
		}, []string{"error unique-dispatches"}},
		"a rule that concerns one spec": {map[string]*Spec{"local/a.md": untitled}, []string{"error required-fields"}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := findings(validateTree(buildTestTree(tc.specs), In(computer.New(), t.TempDir(), Usual))); !slices.Equal(got, tc.want) {
				t.Errorf("found %q, want %q", got, tc.want)
			}
		})
	}
}

func TestValidateTree_OrphanDirectory(t *testing.T) {
	repoRoot := t.TempDir()
	specsDir := filepath.Join(repoRoot, "specs")

	// Create child spec in orphan directory (no parent .md).
	writeTestSpec(t, specsDir, "local/orphan/child.md", makeSpec("Child", "local"))

	tree, err := in(specsDir).build()
	if err != nil {
		t.Fatal(err)
	}
	results := validateTree(tree, In(computer.New(), repoRoot, Usual))

	if !slices.Contains(findings(results), "warning no-orphan-directories") {
		t.Error("expected no-orphan-directories warning")
	}
}

func TestValidateTree_OrphanSpec(t *testing.T) {
	repoRoot := t.TempDir()
	specsDir := filepath.Join(repoRoot, "specs")

	// Create spec with empty subdirectory — should NOT trigger orphan warning.
	writeTestSpec(t, specsDir, "local/thing.md", makeSpec("Thing", "local"))
	if err := os.MkdirAll(filepath.Join(specsDir, "local", "thing"), 0755); err != nil {
		t.Fatal(err)
	}

	tree, err := in(specsDir).build()
	if err != nil {
		t.Fatal(err)
	}
	results := validateTree(tree, In(computer.New(), repoRoot, Usual))

	// No orphan warnings for this case.
	if slices.Contains(findings(results), "warning no-orphan-directories") {
		t.Error("empty subdirectory should not trigger orphan warning")
	}
}
