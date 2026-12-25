// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package prompts_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/spec"
)

// TestNewManager_OverrideRendered verifies that a valid override file in
// userDir is used in place of the embedded default.
func TestNewManager_OverrideRendered(t *testing.T) {
	dir := t.TempDir()
	const override = "Custom title prompt: {{.Prompt}}"
	if err := os.WriteFile(filepath.Join(dir, "title.tmpl"), []byte(override), 0644); err != nil {
		t.Fatal(err)
	}

	mgr := prompts.NewManager(dir)
	got := mgr.Title("hello world")
	if got != "Custom title prompt: hello world" {
		t.Errorf("expected override content, got: %q", got)
	}
}

// TestNewManager_FallsBackToEmbedded verifies that a missing override falls
// back to the embedded template without error.
func TestNewManager_FallsBackToEmbedded(t *testing.T) {
	dir := t.TempDir()
	// No override files written.
	mgr := prompts.NewManager(dir)
	// Should produce non-empty output using the embedded title template.
	got := mgr.Title("my task prompt")
	if strings.TrimSpace(got) == "" {
		t.Error("expected non-empty output from embedded title template, got empty string")
	}
	// The embedded template must not contain the raw Go template syntax.
	if strings.Contains(got, "{{") {
		t.Errorf("embedded template was not rendered: %q", got)
	}
}

// TestNewManager_InvalidOverrideFallsBack verifies that if an override exists
// but fails to parse, the Manager silently falls back to the embedded default.
func TestNewManager_InvalidOverrideFallsBack(t *testing.T) {
	dir := t.TempDir()
	// Write an invalid template.
	if err := os.WriteFile(filepath.Join(dir, "title.tmpl"), []byte("{{broken"), 0644); err != nil {
		t.Fatal(err)
	}

	mgr := prompts.NewManager(dir)
	// Should fall back to the embedded template without panicking.
	got := mgr.Title("my task")
	if strings.TrimSpace(got) == "" {
		t.Error("expected non-empty fallback output, got empty string")
	}
}

// TestValidateTemplate_Valid verifies that a valid Go template passes validation.
func TestValidateTemplate_Valid(t *testing.T) {
	if err := prompts.ValidateTemplate("Hello {{.Name}}"); err != nil {
		t.Errorf("expected nil error for valid template, got: %v", err)
	}
}

// TestValidateTemplate_Invalid verifies that a broken Go template fails validation.
func TestValidateTemplate_Invalid(t *testing.T) {
	if err := prompts.ValidateTemplate("{{broken"); err == nil {
		t.Error("expected error for invalid template, got nil")
	}
}

// TestWriteOverride_Valid writes a valid override and reads it back.
func TestWriteOverride_Valid(t *testing.T) {
	dir := t.TempDir()
	mgr := prompts.NewManager(dir)

	const content = "Override: {{.Prompt}}"
	if err := mgr.WriteOverride("title", content); err != nil {
		t.Fatalf("WriteOverride: %v", err)
	}

	got, hasOverride, err := mgr.Content("title")
	if err != nil {
		t.Fatalf("Content: %v", err)
	}
	if !hasOverride {
		t.Error("expected hasOverride=true after writing")
	}
	if got != content {
		t.Errorf("Content = %q, want %q", got, content)
	}
}

// TestWriteOverride_Invalid returns an error (not nil) for an invalid template
// without writing anything to disk.
func TestWriteOverride_Invalid(t *testing.T) {
	dir := t.TempDir()
	mgr := prompts.NewManager(dir)

	if err := mgr.WriteOverride("title", "{{broken"); err == nil {
		t.Error("expected error for invalid template, got nil")
	}

	// Confirm no file was written.
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Errorf("expected no files in dir, found: %v", entries)
	}
}

// TestWriteOverride_UnknownName returns an error for an unknown template name.
func TestWriteOverride_UnknownName(t *testing.T) {
	mgr := prompts.NewManager(t.TempDir())
	if err := mgr.WriteOverride("does_not_exist", "content"); err == nil {
		t.Error("expected error for unknown template name, got nil")
	}
}

// TestDeleteOverride removes an existing override.
func TestDeleteOverride_ExistingOverride(t *testing.T) {
	dir := t.TempDir()
	mgr := prompts.NewManager(dir)

	if err := mgr.WriteOverride("title", "custom {{.Prompt}}"); err != nil {
		t.Fatal(err)
	}
	if err := mgr.DeleteOverride("title"); err != nil {
		t.Fatalf("DeleteOverride: %v", err)
	}
	_, hasOverride, err := mgr.Content("title")
	if err != nil {
		t.Fatalf("Content after delete: %v", err)
	}
	if hasOverride {
		t.Error("expected hasOverride=false after deleting override")
	}
}

// TestDeleteOverride_MissingReturnsErrNotExist returns an error when no
// override exists to delete.
func TestDeleteOverride_MissingReturnsErrNotExist(t *testing.T) {
	mgr := prompts.NewManager(t.TempDir())
	if err := mgr.DeleteOverride("title"); err == nil {
		t.Error("expected error when no override exists, got nil")
	}
}

// TestContent_AllKnownNames verifies that Content succeeds for all seven
// known template names and returns non-empty embedded defaults.
func TestContent_AllKnownNames(t *testing.T) {
	mgr := prompts.NewManager(t.TempDir())
	for _, name := range mgr.KnownNames() {
		content, hasOverride, err := mgr.Content(name)
		if err != nil {
			t.Errorf("Content(%q): unexpected error: %v", name, err)
			continue
		}
		if hasOverride {
			t.Errorf("Content(%q): unexpected override in clean temp dir", name)
		}
		if strings.TrimSpace(content) == "" {
			t.Errorf("Content(%q): embedded default is empty", name)
		}
	}
}

// TestContent_UnknownName returns an error for an unknown template API name.
func TestContent_UnknownName(t *testing.T) {
	mgr := prompts.NewManager(t.TempDir())
	_, _, err := mgr.Content("nonexistent")
	if err == nil {
		t.Error("expected error for unknown template name, got nil")
	}
}

// TestDefaultManagerRendersEmbedded verifies the package-level Default
// manager (empty userDir) still renders embedded templates correctly.
func TestDefaultManagerRendersEmbedded(t *testing.T) {
	got := prompts.Default.Title("test task")
	if strings.TrimSpace(got) == "" {
		t.Error("Default.Title returned empty string")
	}
}

// TestPromptsDir returns the configured directory.
func TestPromptsDir(t *testing.T) {
	dir := t.TempDir()
	mgr := prompts.NewManager(dir)
	if got := mgr.PromptsDir(); got != dir {
		t.Errorf("PromptsDir() = %q, want %q", got, dir)
	}
}

// TestPromptsDir_Empty returns empty string for Default manager.
func TestPromptsDir_Empty(t *testing.T) {
	if got := prompts.Default.PromptsDir(); got != "" {
		t.Errorf("Default.PromptsDir() = %q, want empty", got)
	}
}

// --- Validate ---

// TestValidate_ParseError verifies that Validate returns an error for a
// syntactically invalid template.
func TestValidate_ParseError(t *testing.T) {
	mgr := prompts.NewManager(t.TempDir())
	err := mgr.Validate("task_prompt_refine", "{{.Unclosed")
	if err == nil {
		t.Fatal("expected error for unclosed template action, got nil")
	}
	if !strings.Contains(err.Error(), "parse") {
		t.Errorf("expected parse error, got: %v", err)
	}
}

// TestValidate_ExecutionError verifies that Validate returns an error when the
// template parses successfully but references a field that does not exist on
// the typed context struct.
func TestValidate_ExecutionError(t *testing.T) {
	mgr := prompts.NewManager(t.TempDir())
	// RefinementData has no field "FieldThatDoesNotExist".
	err := mgr.Validate("task_prompt_refine", "{{.FieldThatDoesNotExist}}")
	if err == nil {
		t.Fatal("expected execution error for unknown field, got nil")
	}
	if !strings.Contains(err.Error(), "execution") {
		t.Errorf("expected execution error, got: %v", err)
	}
}

// TestValidate_ValidOverride verifies that Validate returns nil for a template
// that both parses and executes correctly against the known context.
func TestValidate_ValidOverride(t *testing.T) {
	mgr := prompts.NewManager(t.TempDir())
	if err := mgr.Validate("task_prompt_refine", "Task: {{.Prompt}}"); err != nil {
		t.Errorf("expected nil for valid override, got: %v", err)
	}
}

// TestValidate_UnknownName verifies that Validate returns an error for a name
// that is not in the known template set.
func TestValidate_UnknownName(t *testing.T) {
	mgr := prompts.NewManager(t.TempDir())
	err := mgr.Validate("nonexistent", "some content")
	if err == nil {
		t.Fatal("expected error for unknown template name, got nil")
	}
	if !strings.Contains(err.Error(), "unknown template name") {
		t.Errorf("expected unknown-name error, got: %v", err)
	}
}

// TestValidate_AllKnownNamesWithEmbeddedDefaults verifies that the embedded
// default content passes Validate for every known template name. This acts as
// a regression guard ensuring embedded templates remain self-consistent.
func TestValidate_AllKnownNamesWithEmbeddedDefaults(t *testing.T) {
	mgr := prompts.NewManager(t.TempDir())
	for _, name := range mgr.KnownNames() {
		content, _, err := mgr.Content(name)
		if err != nil {
			t.Fatalf("Content(%q): %v", name, err)
		}
		if err := mgr.Validate(name, content); err != nil {
			t.Errorf("Validate(%q) on embedded default: %v", name, err)
		}
	}
}

// --- Tests for the remaining template renderers ---

// TestOversight_ReturnsNonEmptyRendered verifies that the oversight template
// renders with a sample activity log.
func TestOversight_ReturnsNonEmptyRendered(t *testing.T) {
	mgr := prompts.NewManager(t.TempDir())
	got := mgr.Oversight("Phase 1: analyzed codebase. Phase 2: implemented feature.")
	if strings.TrimSpace(got) == "" {
		t.Error("Oversight returned empty string")
	}
	if strings.Contains(got, "{{") {
		t.Errorf("Oversight returned unreplaced template syntax: %q", got)
	}
}

// TestCommitMessage_ReturnsNonEmptyRendered verifies that the commit message
// template renders with prompt, diff stat, and recent log populated.
func TestCommitMessage_ReturnsNonEmptyRendered(t *testing.T) {
	mgr := prompts.NewManager(t.TempDir())
	data := prompts.CommitData{
		Prompt:    "add user authentication",
		DiffStat:  "3 files changed, 100 insertions(+), 2 deletions(-)",
		RecentLog: "abc1234 previous commit message",
	}
	got := mgr.CommitMessage(data)
	if strings.TrimSpace(got) == "" {
		t.Error("CommitMessage returned empty string")
	}
	if strings.Contains(got, "{{") {
		t.Errorf("CommitMessage returned unreplaced template syntax: %q", got)
	}
}

func TestDriftAssessment_ReturnsNonEmptyRendered(t *testing.T) {
	mgr := prompts.NewManager(t.TempDir())
	got := mgr.DriftAssessment(prompts.DriftData{
		SpecBody:     "# Spec\n\nImplement X.",
		Affects:      "internal/x/",
		ChangedFiles: "internal/x/foo.go",
		Diff:         "+ added a line",
	})
	if strings.TrimSpace(got) == "" {
		t.Error("DriftAssessment returned empty string")
	}
	if strings.Contains(got, "{{") {
		t.Errorf("unreplaced template syntax: %q", got)
	}
	for _, want := range []string{"Implement X.", "internal/x/foo.go", "drift_level", "JSON"} {
		if !strings.Contains(got, want) {
			t.Errorf("rendered prompt missing %q", want)
		}
	}
}

// TestConflictResolution_ReturnsNonEmptyRendered verifies that the conflict
// resolution template renders with container path and default branch populated.
func TestConflictResolution_ReturnsNonEmptyRendered(t *testing.T) {
	mgr := prompts.NewManager(t.TempDir())
	data := prompts.ConflictData{
		ContainerPath: "/workspace/myrepo",
		DefaultBranch: "main",
	}
	got := mgr.ConflictResolution(data)
	if strings.TrimSpace(got) == "" {
		t.Error("ConflictResolution returned empty string")
	}
	if strings.Contains(got, "{{") {
		t.Errorf("ConflictResolution returned unreplaced template syntax: %q", got)
	}
}

// TestTestVerification_ReturnsNonEmptyRendered verifies that the test
// verification template renders with all optional fields (criteria, impl
// result, diff) populated.
func TestTestVerification_ReturnsNonEmptyRendered(t *testing.T) {
	mgr := prompts.NewManager(t.TempDir())
	data := prompts.TestData{
		OriginalPrompt: "build a widget",
		Criteria:       "widget must render in < 100ms",
		ImplResult:     "I implemented the widget",
		Diff:           "--- a/widget.go\n+++ b/widget.go\n@@ -1 +1 @@",
	}
	got := mgr.TestVerification(data)
	if strings.TrimSpace(got) == "" {
		t.Error("TestVerification returned empty string")
	}
	if strings.Contains(got, "{{") {
		t.Errorf("TestVerification returned unreplaced template syntax: %q", got)
	}
}

// TestTestVerification_NoCriteria verifies that the test verification template
// renders when only the required OriginalPrompt is set and all optional fields
// (Criteria, ImplResult, Diff) are empty.
func TestTestVerification_NoCriteria(t *testing.T) {
	mgr := prompts.NewManager(t.TempDir())
	got := mgr.TestVerification(prompts.TestData{OriginalPrompt: "build something"})
	if strings.TrimSpace(got) == "" {
		t.Error("TestVerification without criteria returned empty string")
	}
}

// TestRenderSpec verifies that the spec template renders without error
// and contains key phrases.
func TestRenderSpec(t *testing.T) {
	mgr := prompts.NewManager(t.TempDir())
	got := mgr.Spec()
	if strings.TrimSpace(got) == "" {
		t.Error("Spec returned empty string")
	}
	if strings.Contains(got, "{{") {
		t.Errorf("Spec returned unreplaced template syntax: %q", got)
	}
	for _, phrase := range []string{"spec", "planning", "specs/"} {
		if !strings.Contains(strings.ToLower(got), phrase) {
			t.Errorf("Spec output missing expected phrase %q", phrase)
		}
	}
}

// TestRenderSpec_StatusesMatchModel pins the spec prompt to the lifecycle
// the code enforces: every status the parser knows is listed, so the agent
// never learns a five-state machine while the server runs a seven-state one.
func TestRenderSpec_StatusesMatchModel(t *testing.T) {
	got := prompts.NewManager(t.TempDir()).Spec()
	for _, st := range []spec.Status{
		spec.StatusVague, spec.StatusDrafted, spec.StatusValidated, spec.StatusTesting,
		spec.StatusComplete, spec.StatusStale, spec.StatusArchived,
	} {
		if !strings.Contains(got, "`"+string(st)+"`") {
			t.Errorf("spec prompt does not list status %q", st)
		}
	}
}

// TestRenderSpec_NoHardcodedTracks: track directories come and go, so the
// prompt points the agent at specs/README.md instead of naming a fixed set.
func TestRenderSpec_NoHardcodedTracks(t *testing.T) {
	got := prompts.NewManager(t.TempDir()).Spec()
	if strings.Contains(got, "specs/foundations/") {
		t.Errorf("spec prompt still hardcodes a track directory:\n%s", got)
	}
	if !strings.Contains(got, "specs/README.md") {
		t.Errorf("spec prompt should point at specs/README.md for the live tracks")
	}
}

// TestTestVerification_VerdictMarkersStatedOnce: the verdict contract names
// each marker exactly once. Bare example lines duplicating the markers read
// as output the agent should reproduce, and the parser accepts the marker
// anywhere, so the single instruction is the whole contract.
func TestTestVerification_VerdictMarkersStatedOnce(t *testing.T) {
	got := prompts.NewManager(t.TempDir()).TestVerification(prompts.TestData{OriginalPrompt: "build widget"})
	for _, marker := range []string{"**PASS**", "**FAIL**"} {
		if n := strings.Count(got, marker); n != 1 {
			t.Errorf("%s appears %d times, want 1", marker, n)
		}
	}
}

// TestRenderSpecSystemEmpty_ContainsDirective ensures the empty-tree
// variant actually mentions the /spec-new directive so the agent knows
// how to bootstrap a scaffold.
func TestRenderSpecSystemEmpty_ContainsDirective(t *testing.T) {
	mgr := prompts.NewManager(t.TempDir())
	got := mgr.SpecSystemEmpty()
	if strings.TrimSpace(got) == "" {
		t.Fatal("SpecSystemEmpty returned empty string")
	}
	if strings.Contains(got, "{{") {
		t.Errorf("unreplaced template syntax: %q", got)
	}
	for _, phrase := range []string{"/spec-new", "empty", "clean slate"} {
		if !strings.Contains(strings.ToLower(got), strings.ToLower(phrase)) {
			t.Errorf("missing expected phrase %q in empty-tree prompt", phrase)
		}
	}
}

// TestRenderSpecSystemNonempty_PrefersExisting ensures the non-empty
// variant steers the agent toward editing existing specs rather than
// scaffolding new ones on every turn.
func TestRenderSpecSystemNonempty_PrefersExisting(t *testing.T) {
	mgr := prompts.NewManager(t.TempDir())
	got := mgr.SpecSystemNonempty()
	if strings.TrimSpace(got) == "" {
		t.Fatal("SpecSystemNonempty returned empty string")
	}
	for _, phrase := range []string{"existing", "Edit"} {
		if !strings.Contains(got, phrase) {
			t.Errorf("missing expected phrase %q in non-empty prompt", phrase)
		}
	}
}

// TestPromptRegistry_SpecOverridable exercises the full
// write → render → delete → render cycle for both spec_system_*
// templates. Required by agent-system-prompts.md so that users can
// customize the agent's framing without forking the binary.
func TestPromptRegistry_SpecOverridable(t *testing.T) {
	for _, name := range []string{"spec_system_empty", "spec_system_nonempty"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			mgr := prompts.NewManager(dir)

			// Snapshot the embedded default so we can compare against it
			// after the override is removed.
			defaultBody, hasOverride, err := mgr.Content(name)
			if err != nil {
				t.Fatalf("Content(default): %v", err)
			}
			if hasOverride {
				t.Fatalf("fresh manager should have no override for %s", name)
			}
			if strings.TrimSpace(defaultBody) == "" {
				t.Fatalf("embedded default for %s is empty", name)
			}

			// Write an override and confirm it lands on disk + renders.
			const customBody = "OVERRIDE-MARKER-12345"
			if err := mgr.WriteOverride(name, customBody); err != nil {
				t.Fatalf("WriteOverride: %v", err)
			}
			gotBody, hasOverride, err := mgr.Content(name)
			if err != nil {
				t.Fatalf("Content(after write): %v", err)
			}
			if !hasOverride {
				t.Errorf("expected hasOverride=true after WriteOverride")
			}
			if gotBody != customBody {
				t.Errorf("Content body = %q, want %q", gotBody, customBody)
			}
			// The render path must surface the override, not the embed.
			var rendered string
			switch name {
			case "spec_system_empty":
				rendered = mgr.SpecSystemEmpty()
			case "spec_system_nonempty":
				rendered = mgr.SpecSystemNonempty()
			}
			if !strings.Contains(rendered, "OVERRIDE-MARKER-12345") {
				t.Errorf("rendered prompt did not pick up override; got: %q", rendered)
			}

			// Delete the override and confirm we fall back to the embed.
			if err := mgr.DeleteOverride(name); err != nil {
				t.Fatalf("DeleteOverride: %v", err)
			}
			restored, hasOverride, err := mgr.Content(name)
			if err != nil {
				t.Fatalf("Content(after delete): %v", err)
			}
			if hasOverride {
				t.Errorf("expected hasOverride=false after DeleteOverride")
			}
			if restored != defaultBody {
				t.Errorf("Content after delete = %q, want embedded default %q",
					restored, defaultBody)
			}
		})
	}
}

// TestTestVerification_Sections: a section of the prompt is there when there is
// something to say in it.
func TestTestVerification_Sections(t *testing.T) {
	const task, diff = "build a widget", "+func Widget() {}\n-old code"
	for name, tc := range map[string]struct {
		data            prompts.TestData
		wants, wantsNot []string
	}{
		"the task alone": {
			prompts.TestData{OriginalPrompt: task},
			[]string{task, "Do not modify", "git diff"},
			[]string{"Acceptance Criteria", "Implementation Summary", "Changes Made"},
		},
		"criteria": {
			prompts.TestData{OriginalPrompt: task, Criteria: "must render in 100ms"},
			[]string{task, "Acceptance Criteria", "must render in 100ms"}, nil,
		},
		"what the agent reported": {
			prompts.TestData{OriginalPrompt: task, ImplResult: "I added widget.go"},
			[]string{"Implementation Summary", "I added widget.go"}, nil,
		},
		"the changes": {
			prompts.TestData{OriginalPrompt: task, Diff: diff},
			[]string{"Changes Made", diff, "The diff above is the change set"}, nil,
		},
	} {
		got := prompts.NewManager(t.TempDir()).TestVerification(tc.data)
		for _, want := range tc.wants {
			if !strings.Contains(got, want) {
				t.Errorf("%s: the prompt has no %q", name, want)
			}
		}
		for _, not := range tc.wantsNot {
			if strings.Contains(got, not) {
				t.Errorf("%s: the prompt has %q", name, not)
			}
		}
	}
}
