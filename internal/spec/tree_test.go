// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// makeSpec returns minimal valid spec frontmatter with the given title and track.
func makeSpec(title, track string) string {
	return "---\ntitle: " + title + "\nstatus: drafted\ntrack: " + track +
		"\neffort: small\ncreated: 2026-01-01\nupdated: 2026-01-01\nauthor: test\n" +
		"dispatched_task_id: null\n---\n"
}

// writeTestSpec writes a spec file into the test directory, creating parent dirs.
func writeTestSpec(t *testing.T, specsDir, relPath, content string) {
	t.Helper()
	full := filepath.Join(specsDir, relPath)
	if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(full, []byte(content), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func TestBuildTree_TopLevelLooseSpec(t *testing.T) {
	specsDir := filepath.Join(t.TempDir(), "specs")
	// A loose spec directly under specs/, not inside any track folder.
	writeTestSpec(t, specsDir, "loose.md", makeSpec("Loose", ""))
	// A normal spec inside a track folder still works.
	writeTestSpec(t, specsDir, "local/foo.md", makeSpec("Foo", "local"))
	// A top-level README.md must be ignored, not parsed as a spec.
	writeTestSpec(t, specsDir, "README.md", "# Specs\n\nnot a spec\n")

	tree, err := in(specsDir).build()
	if err != nil {
		t.Fatalf("BuildTree: %v", err)
	}
	if len(tree.Errs) != 0 {
		t.Fatalf("unexpected errors: %v", tree.Errs)
	}

	loose, ok := tree.All["specs/loose.md"]
	if !ok {
		t.Fatal("loose top-level spec is missing from the tree")
	}
	if loose.Value.Track != "" {
		t.Errorf("loose spec Track = %q, want empty (no track)", loose.Value.Track)
	}
	if !loose.IsLeaf {
		t.Error("loose spec should be a leaf root")
	}

	if foo, ok := tree.All["specs/local/foo.md"]; !ok {
		t.Error("track spec specs/local/foo.md is missing")
	} else if foo.Value.Track != "local" {
		t.Errorf("foo Track = %q, want local", foo.Value.Track)
	}

	if _, ok := tree.All["specs/README.md"]; ok {
		t.Error("README.md must not be added to the tree")
	}
}

func TestBuildTree_FreeFormDocNodes(t *testing.T) {
	specsDir := filepath.Join(t.TempDir(), "specs")
	// A frontmatter-less file with an H1 → doc node titled from the H1.
	writeTestSpec(t, specsDir, "00-overview.md", "# 00 — Overview\n\nProse, no frontmatter.\n")
	// A frontmatter-less file with no H1 → title falls back to the filename.
	writeTestSpec(t, specsDir, "raw-notes.md", "just some text, no heading\n")
	// A normal spec still parses as a lifecycle node.
	writeTestSpec(t, specsDir, "local/foo.md", makeSpec("Foo", "local"))
	// A genuinely malformed file (frontmatter opened, broken YAML) stays an error.
	writeTestSpec(t, specsDir, "broken.md", "---\ntitle: [unterminated\n---\n\nbody\n")

	tree, err := in(specsDir).build()
	if err != nil {
		t.Fatalf("BuildTree: %v", err)
	}

	overview, ok := tree.All["specs/00-overview.md"]
	if !ok {
		t.Fatal("frontmatter-less file missing from tree (should be a doc node)")
	}
	if !overview.Value.Doc {
		t.Error("00-overview.md should be marked Doc")
	}
	if overview.Value.Title != "00 — Overview" {
		t.Errorf("doc node Title = %q, want %q", overview.Value.Title, "00 — Overview")
	}
	if overview.Value.Status != "" {
		t.Errorf("doc node Status = %q, want empty", overview.Value.Status)
	}

	notes, ok := tree.All["specs/raw-notes.md"]
	if !ok {
		t.Fatal("frontmatter-less, H1-less file missing from tree")
	}
	if notes.Value.Title != "Raw Notes" {
		t.Errorf("doc node Title = %q, want filename fallback %q", notes.Value.Title, "Raw Notes")
	}

	if foo, ok := tree.All["specs/local/foo.md"]; !ok {
		t.Error("normal spec specs/local/foo.md is missing")
	} else if foo.Value.Doc {
		t.Error("normal spec must not be marked Doc")
	}

	// The malformed file must NOT become a doc node; it stays in tree.Errs.
	if _, ok := tree.All["specs/broken.md"]; ok {
		t.Error("malformed-YAML file must not be added as a doc node")
	}
	if len(tree.Errs) == 0 {
		t.Error("expected a parse error for the malformed file")
	}
}

func TestBuildTree_ParentWithChildren(t *testing.T) {
	specsDir := filepath.Join(t.TempDir(), "specs")
	writeTestSpec(t, specsDir, "local/foo.md", makeSpec("Foo", "local"))
	writeTestSpec(t, specsDir, "local/foo/bar.md", makeSpec("Bar", "local"))
	writeTestSpec(t, specsDir, "local/foo/baz.md", makeSpec("Baz", "local"))

	tree, err := in(specsDir).build()
	if err != nil {
		t.Fatalf("BuildTree: %v", err)
	}
	if len(tree.Errs) != 0 {
		t.Fatalf("unexpected errors: %v", tree.Errs)
	}

	parent, ok := tree.All["specs/local/foo.md"]
	if !ok {
		t.Fatal("parent not found")
	}
	if parent.IsLeaf {
		t.Error("parent should not be leaf")
	}
	if len(parent.Children) != 2 {
		t.Fatalf("Children = %d, want 2", len(parent.Children))
	}
	for _, child := range parent.Children {
		if !child.IsLeaf {
			t.Error("child should be leaf")
		}
		if child.Depth != 1 {
			t.Errorf("child.Depth = %d, want 1", child.Depth)
		}
	}
}

func TestBuildTree_DeepNesting(t *testing.T) {
	specsDir := filepath.Join(t.TempDir(), "specs")
	writeTestSpec(t, specsDir, "foundations/a.md", makeSpec("A", "foundations"))
	writeTestSpec(t, specsDir, "foundations/a/b.md", makeSpec("B", "foundations"))
	writeTestSpec(t, specsDir, "foundations/a/b/c.md", makeSpec("C", "foundations"))
	writeTestSpec(t, specsDir, "foundations/a/d.md", makeSpec("D", "foundations"))
	writeTestSpec(t, specsDir, "foundations/e.md", makeSpec("E", "foundations"))

	tree, err := in(specsDir).build()
	if err != nil {
		t.Fatalf("BuildTree: %v", err)
	}

	var walked []string
	for node := range tree.Walk() {
		walked = append(walked, fmt.Sprintf("%d %s", node.Depth, node.Key))
	}
	want := []string{
		"0 specs/foundations/a.md", "1 specs/foundations/a/b.md", "2 specs/foundations/a/b/c.md",
		"1 specs/foundations/a/d.md", "0 specs/foundations/e.md",
	}
	if !slices.Equal(walked, want) {
		t.Errorf("the specs with their depth are %q, want %q", walked, want)
	}
	for node := range tree.Walk() {
		if node.Depth == 1 {
			break // which ends the walk, or the test panics
		}
	}
}

func TestBuildTree_OrphanDirectory(t *testing.T) {
	specsDir := filepath.Join(t.TempDir(), "specs")
	// Create orphan directory (no matching .md file for "orphan/")
	writeTestSpec(t, specsDir, "local/orphan/child.md", makeSpec("Child", "local"))

	tree, err := in(specsDir).build()
	if err != nil {
		t.Fatalf("BuildTree: %v", err)
	}

	// Child should still be parsed and present.
	child, ok := tree.All["specs/local/orphan/child.md"]
	if !ok {
		t.Fatal("orphan child not found in tree")
	}
	if child.Value.Title != "Child" {
		t.Errorf("Title = %q, want %q", child.Value.Title, "Child")
	}
}

func TestBuildTree_EmptySubdirectory(t *testing.T) {
	specsDir := filepath.Join(t.TempDir(), "specs")
	writeTestSpec(t, specsDir, "local/spec.md", makeSpec("Spec", "local"))
	// Create empty subdirectory matching the spec name.
	if err := os.MkdirAll(filepath.Join(specsDir, "local", "spec"), 0755); err != nil {
		t.Fatal(err)
	}

	tree, err := in(specsDir).build()
	if err != nil {
		t.Fatalf("BuildTree: %v", err)
	}

	node, ok := tree.All["specs/local/spec.md"]
	if !ok {
		t.Fatal("spec not found")
	}
	if !node.IsLeaf {
		t.Error("spec with empty subdirectory should still be leaf")
	}
}

func makeSpecWithBody(title, track, body string) string {
	return "---\ntitle: " + title + "\nstatus: drafted\ntrack: " + track +
		"\neffort: small\ncreated: 2026-01-01\nupdated: 2026-01-01\nauthor: test\n" +
		"dispatched_task_id: null\n---\n\n" + body
}

func TestBuildTree_ChildOrderFromParentBody(t *testing.T) {
	specsDir := filepath.Join(t.TempDir(), "specs")

	// Parent body links children in order: charlie, alpha, bravo.
	parentBody := `# My Spec

## Breakdown

| # | Sub-spec |
|---|----------|
| 1 | [Charlie](parent/charlie.md) |
| 2 | [Alpha](parent/alpha.md) |
| 3 | [Bravo](parent/bravo.md) |
`
	writeTestSpec(t, specsDir, "local/parent.md", makeSpecWithBody("Parent", "local", parentBody))
	writeTestSpec(t, specsDir, "local/parent/alpha.md", makeSpec("Alpha", "local"))
	writeTestSpec(t, specsDir, "local/parent/bravo.md", makeSpec("Bravo", "local"))
	writeTestSpec(t, specsDir, "local/parent/charlie.md", makeSpec("Charlie", "local"))

	tree, err := in(specsDir).build()
	if err != nil {
		t.Fatalf("BuildTree: %v", err)
	}
	if len(tree.Errs) != 0 {
		t.Fatalf("unexpected errors: %v", tree.Errs)
	}

	parent, ok := tree.All["specs/local/parent.md"]
	if !ok {
		t.Fatal("parent not found")
	}
	if len(parent.Children) != 3 {
		t.Fatalf("Children = %d, want 3", len(parent.Children))
	}

	// Without the fix, alphabetical order would be: alpha, bravo, charlie.
	// With the fix, order follows the parent body links: charlie, alpha, bravo.
	wantOrder := []string{
		"specs/local/parent/charlie.md",
		"specs/local/parent/alpha.md",
		"specs/local/parent/bravo.md",
	}
	for i, child := range parent.Children {
		if child.Key != wantOrder[i] {
			t.Errorf("Children[%d].Key = %q, want %q", i, child.Key, wantOrder[i])
		}
	}
}

func TestBuildTree_ChildOrderPartialLinks(t *testing.T) {
	specsDir := filepath.Join(t.TempDir(), "specs")

	// Parent body only links bravo; alpha and charlie should follow in alphabetical order.
	parentBody := "See [Bravo](parent/bravo.md) for details.\n"
	writeTestSpec(t, specsDir, "local/parent.md", makeSpecWithBody("Parent", "local", parentBody))
	writeTestSpec(t, specsDir, "local/parent/alpha.md", makeSpec("Alpha", "local"))
	writeTestSpec(t, specsDir, "local/parent/bravo.md", makeSpec("Bravo", "local"))
	writeTestSpec(t, specsDir, "local/parent/charlie.md", makeSpec("Charlie", "local"))

	tree, err := in(specsDir).build()
	if err != nil {
		t.Fatalf("BuildTree: %v", err)
	}

	parent, _ := tree.All["specs/local/parent.md"]
	wantOrder := []string{
		"specs/local/parent/bravo.md",   // referenced first
		"specs/local/parent/alpha.md",   // unreferenced, alphabetical
		"specs/local/parent/charlie.md", // unreferenced, alphabetical
	}
	for i, child := range parent.Children {
		if child.Key != wantOrder[i] {
			t.Errorf("Children[%d].Key = %q, want %q", i, child.Key, wantOrder[i])
		}
	}
}

func TestBuildTree_EmptySpecsDir(t *testing.T) {
	specsDir := filepath.Join(t.TempDir(), "specs")
	if err := os.MkdirAll(specsDir, 0755); err != nil {
		t.Fatal(err)
	}

	tree, err := in(specsDir).build()
	if err != nil {
		t.Fatalf("BuildTree: %v", err)
	}
	if len(tree.Roots) != 0 {
		t.Errorf("Roots = %d, want 0", len(tree.Roots))
	}
	if len(tree.All) != 0 {
		t.Errorf("All = %d, want 0", len(tree.All))
	}
}

func TestBuildTree_NonexistentDir(t *testing.T) {
	tree, err := in(filepath.Join(t.TempDir(), "nonexistent")).build()
	if err != nil {
		t.Fatalf("BuildTree: %v", err)
	}
	if len(tree.Roots) != 0 {
		t.Errorf("Roots = %d, want 0", len(tree.Roots))
	}
}
