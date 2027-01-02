// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package codebase_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/codebase"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// tree returns a repository with these files at its last commit, and its folder.
func tree(t *testing.T, files map[string]string) (codebase.Tree, string) {
	t.Helper()
	dir := testrepo.New(t, "README.md", "# app\n")
	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("/etc/hosts", filepath.Join(dir, "hosts")); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-q", "-m", "files"}} {
		if out, err := cmdexec.Git(dir, args...).Output(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	commit := testrepo.Tip(t, dir, "main")
	// Only what is in the commit counts.
	if err := os.WriteFile(filepath.Join(dir, "later.txt"), []byte("later"), 0o644); err != nil {
		t.Fatal(err)
	}
	return codebase.Tree{In: computer.New().Repository(dir), Commit: commit}, dir
}

func TestTree_File(t *testing.T) {
	t.Parallel()
	r, dir := tree(t, map[string]string{"a/b.txt": "one\n", "bin": "\x00"})
	for _, c := range []struct {
		name, text string
		folder, ok bool
	}{
		{"a/b.txt", "one\n", false, true},
		{" /a/./b.txt ", "one\n", false, true},
		{"a", "b.txt", true, true},
		{"hosts", "/etc/hosts", false, true}, // where the link leads, and not what is there
		{"../" + filepath.Base(dir) + "/a/b.txt", "", false, false},
		{"a/../../x", "", false, false},
		{"later.txt", "", false, false},
		{"bin", "", false, false},
	} {
		text, folder, err := r.File(t.Context(), c.name)
		if text != c.text || folder != c.folder || (err == nil) != c.ok {
			t.Errorf("File(%q) = %q, %v, %v", c.name, text, folder, err)
		}
	}
}

func TestTree_LinesAndHits(t *testing.T) {
	t.Parallel()
	var long strings.Builder
	for i := range codebase.MostLines + 50 {
		long.WriteString("line " + strconv.Itoa(i+1) + "\n")
	}
	r, _ := tree(t, map[string]string{"long.txt": long.String(), "empty.txt": "", "dots.txt": "a.c\nabc\n"})
	for _, c := range []struct {
		file        string
		from, to    int
		name, first string
	}{
		{"long.txt", 0, 0, "long.txt, lines 1 to 400 of 450", "     1 line 1\n"},
		{"long.txt", 448, 900, "long.txt, lines 448 to 450 of 450", "   448 line 448\n"},
		{"long.txt", 3, 2, "long.txt, lines 3 to 3 of 450", "     3 line 3"},
		{"empty.txt", 0, 0, "empty.txt", "It is empty."},
		{"none.txt", 0, 0, "none.txt", "It cannot be read: there is no such file or folder."},
	} {
		name, text := r.Lines(t.Context(), c.file, c.from, c.to)
		if name != c.name || !strings.HasPrefix(text, c.first) {
			t.Errorf("Lines(%s, %d, %d) = %q, %.60q", c.file, c.from, c.to, name, text)
		}
	}
	// The words are no pattern, and what begins like an option is none.
	for words, want := range map[string]string{"a.c": "dots.txt:1:a.c", "--all": "There are none."} {
		if _, text := r.Hits(t.Context(), words); text != want {
			t.Errorf("Hits(%q) = %q, want %q", words, text, want)
		}
	}
	if _, text := r.Hits(t.Context(), "line"); !strings.HasSuffix(text, "\n[390 more are left out.]") {
		t.Errorf("a word that is everywhere gives %q", text[len(text)-60:])
	}
}

func TestTree_NamesAndRules(t *testing.T) {
	t.Parallel()
	r, _ := tree(t, map[string]string{"AGENTS.md": "Be short.\n", "CLAUDE.md": "Be short.\n", "GEMINI.md": "Test it.\n", "a/b/c.txt": "x"})
	if got := r.Names(t.Context(), 100); !strings.Contains(got, "a/b/c.txt") {
		t.Errorf("the names are %q", got)
	}
	if got := r.Names(t.Context(), 2); strings.Contains(got, "a/b") || !strings.Contains(got, "AGENTS.md") {
		t.Errorf("the names at the top are %q", got)
	}
	if got, want := r.Rules(t.Context()), "From AGENTS.md:\n\nBe short.\n\nFrom GEMINI.md:\n\nTest it."; got != want {
		t.Errorf("the rules are %q, want %q", got, want)
	}
}
