// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/spec/spectest"
)

func scanAll(lines []string) []directive {
	s := &directiveScanner{}
	for _, line := range lines {
		s.scanLine(line)
	}
	return s.found()
}

func TestDirectiveScanner_FencedDirectiveIgnored(t *testing.T) {
	dirs := scanAll([]string{
		"Here is the grammar:",
		"```",
		"/spec-new specs/local/bar.md",
		"```",
		"end of sample.",
	})
	if len(dirs) != 0 {
		t.Fatalf("got %d directives, want 0 (directive was inside a fence)", len(dirs))
	}
}

func TestDirectiveScanner_MultipleDirectives(t *testing.T) {
	dirs := scanAll([]string{
		`/spec-new specs/local/a.md title="A"`,
		"body for A",
		`/spec-new specs/local/b.md title="B"`,
		"body for B line 1",
		"body for B line 2",
	})
	if len(dirs) != 2 {
		t.Fatalf("got %d directives, want 2", len(dirs))
	}
	if dirs[0].Path != "specs/local/a.md" || dirs[0].Body != "body for A" {
		t.Errorf("dir 0 = %+v", dirs[0])
	}
	if dirs[1].Path != "specs/local/b.md" {
		t.Errorf("dir 1 path = %q", dirs[1].Path)
	}
	if !strings.Contains(dirs[1].Body, "body for B line 1") ||
		!strings.Contains(dirs[1].Body, "body for B line 2") {
		t.Errorf("dir 1 body missing expected content: %q", dirs[1].Body)
	}
}

func TestDirectiveScanner_ImbalancedFence(t *testing.T) {
	// A fence that never closes — every subsequent line is inside-fence,
	// including any /spec-new that appears. No directives should be
	// recognized.
	dirs := scanAll([]string{
		"opening normal prose",
		"```",
		"/spec-new specs/local/should-not-register.md",
		"more content with no closing fence",
	})
	if len(dirs) != 0 {
		t.Fatalf("got %d directives, want 0 (directive was inside unclosed fence)", len(dirs))
	}
}

func TestDirectiveScanner_ArgParsing(t *testing.T) {
	dirs := scanAll([]string{
		`/spec-new specs/local/auth.md title="quoted with spaces" status=drafted effort=medium unknown=key`,
	})
	if len(dirs) != 1 {
		t.Fatalf("got %d directives, want 1", len(dirs))
	}
	d := dirs[0]
	if d.Title != "quoted with spaces" {
		t.Errorf("title = %q, want 'quoted with spaces'", d.Title)
	}
	if d.Status != spec.StatusDrafted {
		t.Errorf("status = %q, want drafted", d.Status)
	}
	if d.Effort != spec.EffortMedium {
		t.Errorf("effort = %q, want medium", d.Effort)
	}
}

func TestDirectiveScanner_BodyIncludesMarkdown(t *testing.T) {
	body := []string{
		`/spec-new specs/local/rich.md`,
		"## Background",
		"",
		"A list:",
		"- one",
		"- two",
		"",
		"```go",
		"func Hello() {}",
		"```",
		"",
		"Trailing paragraph.",
	}
	dirs := scanAll(body)
	if len(dirs) != 1 {
		t.Fatalf("got %d directives, want 1", len(dirs))
	}
	d := dirs[0]
	want := strings.Join(body[1:], "\n")
	// Allow trailing blank stripping.
	want = strings.TrimRight(want, "\n")
	if d.Body != want {
		t.Errorf("body mismatch:\n got: %q\nwant: %q", d.Body, want)
	}
}

func TestDirectiveScanner_NoPathDirectiveDropped(t *testing.T) {
	// `/spec-new` with nothing after it is malformed — dropped silently.
	dirs := scanAll([]string{
		`/spec-new`,
		"follow-up line",
	})
	if len(dirs) != 0 {
		t.Fatalf("got %d directives, want 0", len(dirs))
	}
}

// ---------------------------------------------------------------------------
// scaffoldDirective / processDirectives — file-system integration.
// ---------------------------------------------------------------------------

func TestScaffoldDirective_CreatesFileWithFrontmatter(t *testing.T) {
	ws := t.TempDir()
	d := directive{
		Path:  "specs/local/demo.md",
		Title: "Demo",
		Body:  "## Problem\n\nHand-written body content.",
	}
	now := time.Date(2026, 4, 13, 0, 0, 0, 0, time.UTC)
	err := scaffoldDirective(spectest.At(ws, spec.Usual), d, now)
	if err != nil {
		t.Fatalf("scaffoldDirective: %v", err)
	}
	content, err := os.ReadFile(filepath.Join(ws, "specs/local/demo.md"))
	if err != nil {
		t.Fatalf("read scaffolded file: %v", err)
	}
	s := string(content)
	if !strings.HasPrefix(s, "---\n") {
		t.Errorf("expected frontmatter, got: %q", s[:60])
	}
	if !strings.Contains(s, "title: Demo") {
		t.Errorf("missing title in frontmatter: %s", s)
	}
	if !strings.Contains(s, "Hand-written body content.") {
		t.Errorf("body content not appended: %s", s)
	}
	// The body must appear AFTER the closing frontmatter fence.
	idx := strings.Index(s, "---\n")
	idx2 := strings.Index(s[idx+4:], "---\n")
	if idx2 < 0 {
		t.Fatalf("malformed frontmatter (no closing fence)")
	}
	tail := s[idx+4+idx2+4:]
	if !strings.Contains(tail, "Hand-written body content.") {
		t.Errorf("body not in file tail: %q", tail)
	}
}

// TestCreateRequestedSpecs has an agent ask for two specs of which one exists.
// The other is created, and the message about the first is for the spec the chat
// is about.
func TestCreateRequestedSpecs(t *testing.T) {
	ws := t.TempDir()
	spectest.Write(t, ws, "specs/local/taken.md", "x")
	said := []string{"/spec-new specs/local/taken.md\n/spec-new specs/local/free.md", "Body."}
	made, problems := CreateRequestedSpecs(spectest.In(ws), said, "focus.md", time.Now())
	if want := []NewSpec{{Path: "specs/local/free.md", Folder: ws}}; !slices.Equal(made, want) {
		t.Errorf("created %+v, want %+v", made, want)
	}
	if len(problems) != 1 || problems[0].Role != "system" || problems[0].FocusedSpec != "focus.md" ||
		!strings.Contains(problems[0].Content, "specs/local/taken.md, because this file exists already") {
		t.Errorf("messages = %+v, want one about the spec that exists", problems)
	}
	if content := spectest.Read(t, ws, "specs/local/free.md"); !strings.Contains(content, "Body.") {
		t.Errorf("created spec = %q, want the text after the directive", content)
	}
}

// TestCreateRequestedSpecs_InTheRoadmap adds the row of a new spec where the project has a
// roadmap, with the first sentence of its text. Where it has none, none is made.
func TestCreateRequestedSpecs_InTheRoadmap(t *testing.T) {
	said := []string{"/spec-new specs/local/auth.md title=\"Auth\" status=drafted\nKeep the session tokens for a day. It goes like this."}
	with, without := t.TempDir(), t.TempDir()
	spectest.Write(t, with, "specs/README.md", "# Plans\n")
	for _, ws := range []string{with, without} {
		if _, problems := CreateRequestedSpecs(spectest.In(ws), said, "", time.Now()); len(problems) != 0 {
			t.Errorf("problems: %+v", problems)
		}
	}
	const row = "| [auth.md](local/auth.md) | Drafted | Keep the session tokens for a day. |"
	if got := spectest.Read(t, with, "specs/README.md"); !strings.HasPrefix(got, "# Plans\n") || !strings.Contains(got, row) {
		t.Errorf("the roadmap is\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(without, "specs", "README.md")); !os.IsNotExist(err) {
		t.Errorf("a roadmap was made: %v", err)
	}
}

// ---------------------------------------------------------------------------
// CreateNamedSpec + resolveUniqueSpecPath — create-command-expansion spec.
// ---------------------------------------------------------------------------

func TestResolveUniqueSpecPath_CollisionAppendsSuffix(t *testing.T) {
	ws := t.TempDir()
	// Pre-create auth.md so the first candidate collides.
	dir := filepath.Join(ws, "specs/local")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "auth.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := resolveUniqueSpecPath(spectest.In(ws), "specs/local/auth.md")
	if got != "specs/local/auth-2.md" {
		t.Errorf("got %q, want specs/local/auth-2.md", got)
	}
	// A second collision bumps to -3.
	if err := os.WriteFile(filepath.Join(dir, "auth-2.md"), []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}
	got2 := resolveUniqueSpecPath(spectest.In(ws), "specs/local/auth.md")
	if got2 != "specs/local/auth-3.md" {
		t.Errorf("got %q, want specs/local/auth-3.md", got2)
	}
}

func TestCreateNamedSpec_ScaffoldsAndStripsDirective(t *testing.T) {
	ws := t.TempDir()
	prompt := `/spec-new specs/local/auth.md title="Auth"
User requested a spec with title "Auth". Write a first-draft body for it below.
`
	rest, made, err := CreateNamedSpec(prompt, spectest.In(ws), time.Now())
	if err != nil {
		t.Fatalf("CreateNamedSpec: %v", err)
	}
	if want := (NewSpec{Path: "specs/local/auth.md", Folder: ws}); made != want {
		t.Errorf("created %+v, want %+v", made, want)
	}
	// The directive line is removed from the agent-facing prompt.
	if strings.HasPrefix(rest, "/spec-new") {
		t.Errorf("expected directive stripped; got: %q", rest)
	}
	if !strings.Contains(rest, "Write a first-draft body") {
		t.Errorf("body instruction missing: %q", rest)
	}
	// File exists with frontmatter.
	body, err := os.ReadFile(filepath.Join(ws, made.Path))
	if err != nil {
		t.Fatalf("read scaffolded file: %v", err)
	}
	if !strings.Contains(string(body), "title: Auth") {
		t.Errorf("frontmatter missing title: %s", body)
	}
}

func TestCreateNamedSpec_CollisionBumpsSuffix(t *testing.T) {
	ws := t.TempDir()
	// Pre-create a collision.
	dir := filepath.Join(ws, "specs/local")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "auth.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	prompt := `/spec-new specs/local/auth.md title="Auth"
Body.
`
	_, made, err := CreateNamedSpec(prompt, spectest.In(ws), time.Now())
	if err != nil {
		t.Fatalf("CreateNamedSpec: %v", err)
	}
	if made.Path != "specs/local/auth-2.md" {
		t.Errorf("path = %q, want specs/local/auth-2.md", made.Path)
	}
	if _, err := os.Stat(filepath.Join(ws, made.Path)); err != nil {
		t.Errorf("spec not created at %s: %v", made.Path, err)
	}
}

func TestCreateNamedSpec_NoDirectivePassThrough(t *testing.T) {
	prompt := "Just a plain message.\n"
	rest, made, err := CreateNamedSpec(prompt, spectest.In(t.TempDir()), time.Now())
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if made != (NewSpec{}) {
		t.Errorf("created %+v, want none", made)
	}
	if rest != prompt {
		t.Errorf("prompt mutated: %q", rest)
	}
}

func TestCreateNamedSpec_InvalidDirectiveErrors(t *testing.T) {
	ws := t.TempDir()
	// No path after /spec-new — invalid.
	prompt := "/spec-new\nsome body\n"
	_, _, err := CreateNamedSpec(prompt, spectest.In(ws), time.Now())
	if err == nil {
		t.Fatalf("expected error for missing path")
	}
	// Path missing the specs/<track>/ prefix — invalid.
	prompt2 := "/spec-new foo.md\nbody\n"
	_, _, err2 := CreateNamedSpec(prompt2, spectest.In(ws), time.Now())
	if err2 == nil {
		t.Fatalf("expected error for bad path")
	}
}

func TestCreateNamedSpec_EmptySlugFromBlankCreate(t *testing.T) {
	// Simulates `/create` (no args) after template expansion: the
	// slug helper returns "" so the directive path becomes
	// specs/local/.md — invalid. CreateNamedSpec must surface that.
	ws := t.TempDir()
	prompt := "/spec-new specs/local/.md title=\"\"\nbody\n"
	_, _, err := CreateNamedSpec(prompt, spectest.In(ws), time.Now())
	if err == nil {
		t.Fatalf("expected error for empty slug path")
	}
}
