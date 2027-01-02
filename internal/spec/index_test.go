// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// writeReadme creates a specs/README.md at the given workspace root
// with the supplied body. Parent directories are created as needed.
func writeReadme(t *testing.T, workspace, body string) string {
	t.Helper()
	path := filepath.Join(workspace, "specs", "README.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestResolveIndex_NoReadme(t *testing.T) {
	if idx := ResolveIndex(inFolders(t.TempDir())[0]); idx != nil {
		t.Errorf("expected nil Index when README is missing, got %+v", idx)
	}
}

func TestResolveIndex_OfAPlace(t *testing.T) {
	dir := t.TempDir()
	writeReadme(t, dir, "# Alpha\n")
	idx := ResolveIndex(inFolders(dir)[0])
	if idx == nil || idx.Workspace != dir || idx.Title != "Alpha" || idx.Path != "specs/README.md" {
		t.Errorf("got %+v, want the roadmap Alpha of %q", idx, dir)
	}
}

func TestResolveIndex_TitleFallback(t *testing.T) {
	dir := t.TempDir()
	// File exists but has no H1 heading — fallback kicks in.
	writeReadme(t, dir, "No heading here.\n\nJust paragraphs.\n")

	idx := ResolveIndex(inFolders(dir)[0])
	if idx == nil {
		t.Fatal("expected non-nil Index")
	}
	if idx.Title != indexFallbackTitle {
		t.Errorf("title = %q, want fallback %q", idx.Title, indexFallbackTitle)
	}
}

func TestResolveIndex_MtimeSet(t *testing.T) {
	dir := t.TempDir()
	path := writeReadme(t, dir, "# X\n")

	// Force a known mtime so the test doesn't race with the filesystem clock.
	want := time.Date(2026, 3, 15, 12, 0, 0, 0, time.UTC)
	if err := os.Chtimes(path, want, want); err != nil {
		t.Skipf("Chtimes not supported: %v", err)
	}

	idx := ResolveIndex(inFolders(dir)[0])
	if !idx.Modified.Equal(want) {
		t.Errorf("Modified = %v, want %v", idx.Modified, want)
	}
}

func TestResolveIndex_IgnoresSkipsCases(t *testing.T) {
	// README exists as a directory — should be ignored and fall through.
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "specs", "README.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	idx := ResolveIndex(inFolders(dir)[0])
	if idx != nil {
		t.Errorf("expected nil Index when README.md is a directory, got %+v", idx)
	}
}

func TestResolveIndex_TitleWithMultilineContent(t *testing.T) {
	// Body with headings at levels other than H1 — skipped, fallback wins.
	dir := t.TempDir()
	body := `#
## Second level
Paragraph.

# Real First Heading
`
	writeReadme(t, dir, body)
	idx := ResolveIndex(inFolders(dir)[0])
	// First "# " is blank — we skip, then find "Real First Heading".
	if idx.Title != "Real First Heading" {
		t.Errorf("title = %q, want %q", idx.Title, "Real First Heading")
	}
}

func TestReadFirstH1_ScanLimit(t *testing.T) {
	dir := t.TempDir()
	// Put the H1 past the scan limit — should hit fallback.
	var b strings.Builder
	for range indexTitleScanMax + 5 {
		b.WriteString("filler line\n")
	}
	b.WriteString("# Too Late Heading\n")

	path := filepath.Join(dir, "specs", "README.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	title, err := in(filepath.Dir(path)).firstH1At(roadmap, "Fallback")
	if err != nil {
		t.Fatalf("firstH1At: %v", err)
	}
	if title != "Fallback" {
		t.Errorf("title = %q, want fallback", title)
	}
}
