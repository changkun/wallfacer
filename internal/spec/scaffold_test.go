// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/place/computer"
)

// fixedNow is a deterministic timestamp used across scaffold tests so
// rendered output is stable and independent of the host clock.
var fixedNow = time.Date(2026, 4, 12, 10, 0, 0, 0, time.UTC)

// scaffoldChdir parks the test in a temp directory so Scaffold's
// repo-relative path contract (`specs/<track>/...`) resolves to the
// temp cwd. Returns the absolute temp path; restores the prior cwd
// via t.Cleanup.
func scaffoldChdir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
	return dir
}

func TestScaffold_HappyPath(t *testing.T) {
	scaffoldChdir(t)
	path := "specs/local/foo.md"

	got, err := Scaffold(ScaffoldOptions{
		Place:  In(computer.New(), ".", Usual),
		Path:   path,
		Title:  "Foo",
		Status: StatusDrafted,
		Effort: EffortLarge,
		Author: "Tester",
		Now:    fixedNow,
	})
	if err != nil {
		t.Fatalf("Scaffold: %v", err)
	}
	if want := filepath.FromSlash(path); got != want {
		t.Errorf("returned path = %q, want %q", got, want)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read created file: %v", err)
	}
	body := string(data)

	for _, want := range []string{
		"title: Foo",
		"status: drafted",
		"effort: large",
		"author: Tester",
		"created: 2026-04-12",
		"updated: 2026-04-12",
		"depends_on: []",
		"dispatched_task_id: null",
		"# Foo",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q\nfull:\n%s", want, body)
		}
	}
}

// TestScaffold_Defaults checks what a spec gets that is asked for by its path alone. The
// author is whom git names, or "unknown", and never blank.
func TestScaffold_Defaults(t *testing.T) {
	scaffoldChdir(t)
	path := "specs/local/foo-bar.md"

	if _, err := Scaffold(ScaffoldOptions{Place: In(computer.New(), ".", Usual), Path: path, Now: fixedNow}); err != nil {
		t.Fatalf("Scaffold: %v", err)
	}
	data, _ := os.ReadFile(path)
	for _, want := range []string{"title: Foo Bar\n", "status: vague\n", "effort: medium\n"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("missing %q in:\n%s", want, data)
		}
	}
	if s, err := ParseFile(path); err != nil || strings.TrimSpace(s.Author) == "" {
		t.Errorf("the spec has no author (%v):\n%s", err, data)
	}
}

// The author of a spec is whom its folder names, wherever the server was started.
func TestScaffold_AuthorOfTheFolder(t *testing.T) {
	scaffoldChdir(t)
	folder := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.name", "Ada"}} {
		if out, err := exec.Command("git", append([]string{"-C", folder}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	path, err := Scaffold(ScaffoldOptions{Place: In(computer.New(), folder, Usual), Path: "specs/local/foo.md"})
	if err != nil {
		t.Fatal(err)
	}
	if s, err := ParseFile(path); err != nil || s.Author != "Ada" {
		t.Errorf("the author is %q, %v", s.Author, err)
	}
	plain := filepath.Join(folder, "specs", "local", "plain.md")
	if err := os.WriteFile(plain, []byte("# Plain\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (File{Place: In(computer.New(), folder, Usual), Path: "specs/local/plain.md", Abs: plain}).Adopt(t.Context()); err != nil {
		t.Fatal(err)
	}
	if s, err := ParseFile(plain); err != nil || s.Author != "Ada" {
		t.Errorf("the author of a document that became a spec is %q, %v", s.Author, err)
	}
}

// TestScaffold_WithText gives a spec that comes with its text nothing else than its heading.
func TestScaffold_WithText(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	for path, text := range map[string]string{"specs/a/plain.md": "\n## Problem\n\nIt is slow.\n", "specs/a/headed.md": "# Speed\n\n## Problem\n\nIt is slow."} {
		abs, err := Scaffold(ScaffoldOptions{Place: In(computer.New(), folder, Usual), Path: path, Title: "Speed", Body: text, Now: fixedNow})
		if err != nil {
			t.Fatal(err)
		}
		if s, err := ParseFile(abs); err != nil || strings.TrimSpace(s.Body) != "# Speed\n\n## Problem\n\nIt is slow." {
			t.Errorf("%s has the text %q (%v)", path, s.Body, err)
		}
	}
}

func TestScaffold_RejectsInvalidStatus(t *testing.T) {
	scaffoldChdir(t)
	path := "specs/local/bad.md"
	_, err := Scaffold(ScaffoldOptions{
		Place:  In(computer.New(), ".", Usual),
		Path:   path,
		Status: Status("frobnicated"),
		Now:    fixedNow,
	})
	if err == nil {
		t.Error("expected error for invalid status, got nil")
	}
	if _, statErr := os.Stat(path); statErr == nil {
		t.Error("file should not be created when validation fails")
	}
}

func TestScaffold_RejectsInvalidEffort(t *testing.T) {
	scaffoldChdir(t)
	_, err := Scaffold(ScaffoldOptions{
		Place:  In(computer.New(), ".", Usual),
		Path:   "specs/local/bad.md",
		Effort: Effort("huge"),
		Now:    fixedNow,
	})
	if err == nil {
		t.Error("expected error for invalid effort, got nil")
	}
}

func TestScaffold_RejectsPathOutsideSpecs(t *testing.T) {
	scaffoldChdir(t)
	cases := []string{
		"other/foo.md",              // not under specs/
		"specs/foo.md",              // missing track directory
		"/tmp/abs/specs/local/x.md", // absolute path — validator expects repo-relative
	}
	for _, p := range cases {
		_, err := Scaffold(ScaffoldOptions{Place: In(computer.New(), ".", Usual), Path: p, Now: fixedNow})
		if err == nil {
			t.Errorf("Scaffold(%q) expected error, got nil", p)
		}
	}
}

func TestScaffold_RejectsExistingFileWithoutForce(t *testing.T) {
	scaffoldChdir(t)
	path := "specs/local/exists.md"

	if _, err := Scaffold(ScaffoldOptions{Place: In(computer.New(), ".", Usual), Path: path, Now: fixedNow}); err != nil {
		t.Fatalf("first Scaffold: %v", err)
	}
	_, err := Scaffold(ScaffoldOptions{Place: In(computer.New(), ".", Usual), Path: path, Now: fixedNow})
	if err == nil {
		t.Error("second Scaffold should error without Force")
	}
}

func TestScaffold_ForceOverwrites(t *testing.T) {
	scaffoldChdir(t)
	path := "specs/local/overwrite.md"

	if _, err := Scaffold(ScaffoldOptions{Place: In(computer.New(), ".", Usual), Path: path, Title: "First", Now: fixedNow}); err != nil {
		t.Fatalf("first Scaffold: %v", err)
	}
	writeReadme(t, ".", "# Specs\n")
	if err := AddToRoadmap(In(computer.New(), ".", Usual), Meta{Path: path, Status: StatusVague}); err != nil {
		t.Fatal(err)
	}
	if _, err := Scaffold(ScaffoldOptions{Place: In(computer.New(), ".", Usual), Path: path, Title: "Second", Status: StatusDrafted, Force: true, Now: fixedNow}); err != nil {
		t.Fatalf("force Scaffold: %v", err)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "title: Second\n") {
		t.Errorf("expected overwritten title, got:\n%s", data)
	}
	if rows, _ := os.ReadFile("specs/README.md"); !strings.Contains(string(rows), "| [overwrite.md](local/overwrite.md) | Drafted |") {
		t.Errorf("the roadmap does not say the new status:\n%s", rows)
	}
}

func TestScaffold_DependsOnList(t *testing.T) {
	scaffoldChdir(t)
	path := "specs/local/deps.md"

	_, err := Scaffold(ScaffoldOptions{
		Place:     In(computer.New(), ".", Usual),
		Path:      path,
		DependsOn: []string{"specs/foundations/a.md", "specs/foundations/b.md"},
		Now:       fixedNow,
	})
	if err != nil {
		t.Fatalf("Scaffold: %v", err)
	}
	data, _ := os.ReadFile(path)
	body := string(data)
	if !strings.Contains(body, "depends_on:\n  - specs/foundations/a.md\n  - specs/foundations/b.md\n") {
		t.Errorf("expected depends_on YAML list, got:\n%s", body)
	}
	if strings.Contains(body, "depends_on: []") {
		t.Errorf("depends_on should not be rendered as empty list when DependsOn is set")
	}
}

// TestScaffold_ValidatesViaSpecValidate is the contract test: the
// scaffold output, parsed back via ParseFile + validateSpec, must pass
// with zero errors. Guards against drift between the skeleton template
// and the validator.
func TestScaffold_ValidatesViaSpecValidate(t *testing.T) {
	dir := scaffoldChdir(t)
	path := "specs/local/roundtrip.md"

	if _, err := Scaffold(ScaffoldOptions{
		Place:  In(computer.New(), ".", Usual),
		Path:   path,
		Title:  "Round Trip",
		Status: StatusDrafted,
		Effort: EffortMedium,
		Author: "Tester",
		Now:    fixedNow,
	}); err != nil {
		t.Fatalf("Scaffold: %v", err)
	}

	s, err := ParseFile(path)
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	results := validateSpec(s, In(computer.New(), dir, Usual), true, nil)
	for _, r := range results {
		if r.Severity == SeverityError {
			t.Errorf("validation error %q: %s", r.Rule, r.Message)
		}
	}
}

func TestTitleFromFilename(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"specs/local/my-feature.md", "My Feature"},
		{"foo.md", "Foo"},
		{"my_snake_case.md", "My Snake Case"},
		{"mixed-under_score.md", "Mixed Under Score"},
		{"Already-Titled.md", "Already Titled"},
		{"singleword.md", "Singleword"},
	}
	for _, c := range cases {
		if got := TitleFromFilename(c.in); got != c.want {
			t.Errorf("TitleFromFilename(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestValidateSpecPath(t *testing.T) {
	cases := []struct {
		in      string
		wantErr bool
	}{
		{"specs/local/foo.md", false},
		{"specs/local/sub/foo.md", false},
		{"specs/foundations/backend.md", false},
		{"foo.md", true},              // not under specs/
		{"specs/foo.md", true},        // missing track directory
		{"specs/local/foo.txt", true}, // wrong extension
		{"specs/local/foo", true},     // no extension
		{"specs//foo.md", true},       // empty track
	}
	for _, c := range cases {
		err := ValidateSpecPath(c.in)
		if (err != nil) != c.wantErr {
			t.Errorf("ValidateSpecPath(%q) err=%v, wantErr=%v", c.in, err, c.wantErr)
		}
	}
}

// TestRenderSkeleton_UnsafeTitleRoundTrips guards against agent-controlled
// titles/authors breaking the frontmatter YAML. A title containing colon-space
// or a leading flow indicator must still parse and round-trip via ParseBytes,
// otherwise the scaffolded spec silently drops from the tree on next load.
func TestRenderSkeleton_UnsafeTitleRoundTrips(t *testing.T) {
	cases := []struct {
		name  string
		title string
	}{
		{"colon space", "Foo: Bar"},
		{"leading flow indicator", "[foo] do the thing"},
		{"leading brace", "{inline}"},
		{"leading ampersand", "&anchor"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := RenderSkeleton(tc.title, StatusVague, EffortMedium, "Test User", nil, fixedNow)
			s, err := ParseBytes([]byte(got), "specs/local/x.md")
			if err != nil {
				t.Fatalf("ParseBytes returned error for title %q: %v\nrendered:\n%s", tc.title, err, got)
			}
			if s.Title != tc.title {
				t.Errorf("Title = %q; want %q", s.Title, tc.title)
			}
		})
	}
}
