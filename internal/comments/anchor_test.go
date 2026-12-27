// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package comments

import (
	"reflect"
	"strings"
	"testing"
)

// TestNormalizeLine checks the three frozen normalization steps and the
// deliberate preservation of leading indentation (content, not noise).
func TestNormalizeLine(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"trailing whitespace stripped", "hello world   ", "hello world"},
		{"internal runs collapsed", "a    b\t\tc", "a b c"},
		{"leading indentation preserved", "    - nested item", "    - nested item"},
		{"tabs in indent preserved", "\t- tabbed", "\t- tabbed"},
		{"heading hashes kept", "##   Heading   text  ", "## Heading text"},
		{"bullet kept", "- a   bullet", "- a bullet"},
		{"mixed indent then collapse", "  word1    word2  ", "  word1 word2"},
		{"empty", "", ""},
		{"only whitespace", "   \t ", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := normalizeLine(tt.in); got != tt.want {
				t.Errorf("normalizeLine(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// TestLineHashFixture is the shared-fixture portability test (acceptance
// criterion 7). It pins exact hashes for fixed inputs so ANY future change to
// normalizeLine or LineHash breaks this test on purpose: the coordinator stores
// these hashes and the future git-export serializer must recompute the same
// values for the same normalized lines, so the contract is frozen here.
func TestLineHashFixture(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "heading",
			in:   "## Anchoring across spec edits",
			want: "0cda45d229b4538c8e5ac4ce68e47ac62a25c775b44802b49676ec6dc9bb5460",
		},
		{
			name: "messy whitespace bullet",
			in:   "  - a nested bullet   with   spaces  ",
			want: "b7364ea6652e0bae100b6356c7853b627793ee81a74d4d402f291805061c7532",
		},
		{
			name: "plain sentence",
			in:   "The anchor must recompute identically.",
			want: "e0fc5e57e1e8979f625a1e171bc8563083714242bd8f876acc85f33b8e9e1b88",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := LineHash(normalizeLine(tt.in))
			if got != tt.want {
				t.Errorf("LineHash(normalizeLine(%q)) = %s, want %s", tt.in, got, tt.want)
			}
		})
	}
}

// TestLineHashUnicodeNFC proves NFC actually runs: a decomposed "e + combining
// acute" must hash identically to the precomposed "é", and to the frozen
// fixture value. Building the input from explicit runes makes the byte sequence
// unambiguous regardless of how this source file is saved.
func TestLineHashUnicodeNFC(t *testing.T) {
	const want = "5a5b25a1d214cd6bdd0d1fb91ffaa37525021e5af737aa5653273ed807eeefe3"

	decomposed := "caf" + "e" + "́" + " normalization" // e + U+0301
	precomposed := "café normalization"                // é

	gotD := LineHash(normalizeLine(decomposed))
	gotP := LineHash(normalizeLine(precomposed))

	if gotD != gotP {
		t.Errorf("decomposed hash %s != precomposed hash %s (NFC did not run)", gotD, gotP)
	}
	if gotD != want {
		t.Errorf("unicode fixture hash = %s, want %s", gotD, want)
	}
}

const sampleBody = `# Inline Spec Comments

Intro paragraph one.

## Anchoring across spec edits

The hard part. A thread pins to a line.

### Anchor fields

Field one is the section path.
Field two is the line hash.
Field three is the prefix window.

### Normalization

Before hashing each line is normalized.

## Real-time relay

Two hops, kept distinct.
`

func TestAnchorOfSectionPath(t *testing.T) {
	// Line "Field two is the line hash." is under
	// Anchoring across spec edits > Anchor fields.
	lines := bodyLines(sampleBody)
	var target int
	for i, l := range lines {
		if l == "Field two is the line hash." {
			target = i + 1
		}
	}
	if target == 0 {
		t.Fatal("target line not found")
	}

	a := AnchorOf(sampleBody, Lines{target, target}, true)
	want := []string{"Anchoring across spec edits", "Anchor fields"}
	if !reflect.DeepEqual(a.SectionPath, want) {
		t.Errorf("SectionPath = %v, want %v", a.SectionPath, want)
	}
	if a.LineHint != target {
		t.Errorf("LineHint = %d, want %d", a.LineHint, target)
	}
	if a.ExactText != "Field two is the line hash." {
		t.Errorf("ExactText = %q", a.ExactText)
	}
	if a.LineHash != LineHash(normalizeLine("Field two is the line hash.")) {
		t.Errorf("LineHash mismatch")
	}
	if a.CommitSHA != "" || a.BlobSHA != "" {
		t.Errorf("git SHAs should be empty, got %q/%q", a.CommitSHA, a.BlobSHA)
	}
	// Prefix/Suffix are the 3 physical adjacent lines, normalized (including
	// blanks and heading lines), per "up to 3 normalized lines before/after".
	if a.Prefix != "### Anchor fields\n\nField one is the section path." {
		t.Errorf("Prefix = %q", a.Prefix)
	}
	if a.Suffix != "Field three is the prefix window.\n\n### Normalization" {
		t.Errorf("Suffix = %q", a.Suffix)
	}
}

// TestAnchorOfIgnoresFencedHashes verifies a '#' line inside a code fence
// is not treated as a heading in the section path.
func TestAnchorOfIgnoresFencedHashes(t *testing.T) {
	body := `# Title

## Real section

` + "```" + `
# this is a shell comment, not a heading
some code line
` + "```" + `

target line here
`
	lines := bodyLines(body)
	var target int
	for i, l := range lines {
		if l == "target line here" {
			target = i + 1
		}
	}
	a := AnchorOf(body, Lines{target, target}, true)
	// H1 "Title" is excluded from the trail; the fenced "# ..." line must not
	// appear either.
	want := []string{"Real section"}
	if !reflect.DeepEqual(a.SectionPath, want) {
		t.Errorf("SectionPath = %v, want %v (fenced # leaked or H1 included)", a.SectionPath, want)
	}
}

func TestSlugify(t *testing.T) {
	tests := map[string]string{
		"Anchor fields":            "anchor-fields",
		"  Real-time relay  ":      "real-time-relay",
		"Step 2 (exact-ambiguous)": "step-2-exact-ambiguous",
		"UPPER Case":               "upper-case",
	}
	for in, want := range tests {
		if got := slugify(in); got != want {
			t.Errorf("slugify(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestJaccardEdges(t *testing.T) {
	if jaccard("", "") != 1.0 {
		t.Error("both-empty should be 1.0")
	}
	if jaccard("a b", "") != 0.0 {
		t.Error("one-empty should be 0.0")
	}
	if jaccard("a b c", "a b c") != 1.0 {
		t.Error("identical should be 1.0")
	}
	// {a,b} vs {b,c}: inter=1, union=3 -> 1/3
	if got := jaccard("a b", "b c"); got < 0.33 || got > 0.34 {
		t.Errorf("partial overlap = %v, want ~0.333", got)
	}
}

// Helpers.

func lineOf(t *testing.T, body, want string) int {
	t.Helper()
	for i, l := range bodyLines(body) {
		if l == want {
			return i + 1
		}
	}
	t.Fatalf("line %q not found in body", want)
	return 0
}

func replace(body, old, repl string) string {
	return strings.ReplaceAll(body, old, repl)
}
