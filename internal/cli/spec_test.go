// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/spec"
)

// writeSpecFile stages a spec file with the given frontmatter + body on
// disk, creating parent directories as needed.
func writeSpecFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// validSpec returns a minimally-valid spec body. Per-spec validation will
// pass (modulo affects-paths-exist warnings when the referenced directory
// does not exist on disk — use affects: [] to avoid those).
func validSpec(title string) string {
	return "---\n" +
		"title: " + title + "\n" +
		"status: drafted\n" +
		"depends_on: []\n" +
		"affects: []\n" +
		"effort: small\n" +
		"created: 2026-04-12\n" +
		"updated: 2026-04-12\n" +
		"author: test\n" +
		"dispatched_task_id: null\n" +
		"---\n\n" +
		"# " + title + "\n"
}

func TestFilterSeverity_ErrorsOnly(t *testing.T) {
	results := []spec.Result{
		{Severity: spec.SeverityError, Rule: "r1"},
		{Severity: spec.SeverityWarning, Rule: "r2"},
		{Severity: spec.SeverityError, Rule: "r3"},
	}
	got := filterSeverity(results, spec.SeverityError)
	if len(got) != 2 {
		t.Fatalf("got %d results, want 2", len(got))
	}
	for _, r := range got {
		if r.Severity != spec.SeverityError {
			t.Errorf("warning leaked into errors-only filter: %+v", r)
		}
	}
}

// TestRunSpecNew_EndToEnd_CreatesFileAndValidates exercises the full
// subcommand wrapper with flag parsing. Runs in a temp cwd so the
// "specs" prefix resolves locally. Logic-level coverage for scaffold
// defaults, validation, and rendering lives in
// internal/spec/scaffold_test.go — this test only guards the CLI
// wrapper's argv parsing and error translation.
func TestRunSpecNew_EndToEnd_CreatesFileAndValidates(t *testing.T) {
	restore := chdir(t, t.TempDir())
	defer restore()

	// runSpecNew calls os.Exit on errors, so we only test the happy
	// path here. Flag-error branches have dedicated unit coverage above.
	runSpecNew([]string{
		"-title", "End To End",
		"-status", "drafted",
		"-effort", "large",
		"-author", "Tester",
		"specs/local/e2e.md",
	})

	data, err := os.ReadFile("specs/local/e2e.md")
	if err != nil {
		t.Fatalf("read created file: %v", err)
	}
	body := string(data)
	for _, want := range []string{
		"title: End To End",
		"status: drafted",
		"effort: large",
		"author: Tester",
		"# End To End",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("expected %q in created spec", want)
		}
	}

	// Spec must validate cleanly — zero errors.
	tree, err := spec.BuildTree("specs")
	if err != nil {
		t.Fatalf("BuildTree: %v", err)
	}
	results := spec.ValidateTree(tree, ".")
	for _, r := range results {
		if r.Severity == spec.SeverityError {
			t.Errorf("generated spec produced validation error: %+v", r)
		}
	}
}

// chdir temporarily changes the process working directory for the
// duration of a test; the returned function restores the prior cwd.
func chdir(t *testing.T, dir string) func() {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	return func() {
		_ = os.Chdir(old)
	}
}
