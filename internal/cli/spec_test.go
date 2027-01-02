// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/specplace"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/workspace"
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

func TestOnlyErrors(t *testing.T) {
	results := []spec.Result{
		{Severity: spec.SeverityError, Rule: "r1"},
		{Severity: spec.SeverityWarning, Rule: "r2"},
		{Severity: spec.SeverityError, Rule: "r3"},
	}
	got := onlyErrors(results)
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
	runSpecNew("", []string{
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
	_, results, err := spectest.At(".", spec.Usual).Check()
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	for _, r := range results {
		if r.Severity == spec.SeverityError {
			t.Errorf("generated spec produced validation error: %+v", r)
		}
	}
}

// chdir temporarily changes the process working directory for the
// duration of a test; the returned function restores the prior cwd.
// TestRunSpecNew_InTheApp makes a spec in a repository whose specs are in the app, from a folder
// of it, and checks it there.
func TestRunSpecNew_InTheApp(t *testing.T) {
	repo, configDir := spectest.Repo(t), t.TempDir()
	if _, err := workspace.NewManager(workspace.Config{Code: computer.New(), ConfigDir: configDir}).Create("App", []string{repo}, ""); err != nil {
		t.Fatal(err)
	}
	below := filepath.Join(repo, "cmd")
	if err := os.Mkdir(below, 0o755); err != nil {
		t.Fatal(err)
	}
	defer chdir(t, below)()
	runSpecNew(configDir, []string{"-title", "Login", "specs/default/login.md"})
	runSpecValidate(configDir, []string{"specs/default/login.md"})

	place := specplace.New(computer.New(), configDir).InApp(repo)
	if made, err := spec.ParseFile(place.File("specs/default/login.md")); err != nil || made.Title != "Login" {
		t.Errorf("the spec in the app is %+v, %v", made, err)
	}
	if left := testrepo.Git(t, place.Versioned(), "status", "--porcelain", "--", "specs"); left != "" {
		t.Errorf("the app has no version of %q", left)
	}
	if left := testrepo.Git(t, repo, "status", "--porcelain"); left != "" {
		t.Errorf("the repository has got %q", left)
	}
}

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
