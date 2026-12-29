// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package material_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/material"
)

// TestTell_WhatIsShortStandsInThePrompt checks texts up to the limit, which counts characters
// and holds for all pieces together.
func TestTell_WhatIsShortStandsInThePrompt(t *testing.T) {
	parent := t.TempDir()
	f := material.In(parent)
	half := strings.Repeat("é", material.Limit/2)
	got, err := f.Tell(material.Piece{Name: "a", Text: half + "\n"}, material.Piece{Name: "b", Text: half})
	if err != nil || got != half+"\n\n"+half {
		t.Errorf("Tell = %d characters, %v; want both texts", len([]rune(got)), err)
	}
	if left, _ := os.ReadDir(parent); f.Path() != "" || len(left) != 0 {
		t.Errorf("there is a folder %q with nothing to read", f.Path())
	}
	if err := f.Remove(); err != nil {
		t.Error(err)
	}
}

// TestTell_WhatIsLongIsAFile checks that a prompt names the files of a long text, that these
// have all of it, and that they go.
func TestTell_WhatIsLongIsAFile(t *testing.T) {
	parent := t.TempDir()
	f := material.In(parent)
	first := strings.Repeat("a", material.Limit) + " the end\n"
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("", 3600))
	got, err := f.Tell(material.Piece{Name: "turn-1.txt", Text: first, At: at}, material.Piece{Name: "turn-2.txt", Text: "short"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := f.Tell(material.Piece{Name: "spec.md", Text: first})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{f.Path(), "- turn-1.txt, 4 KB, began 2026-01-02T03:04:05+01:00", "- turn-2.txt, 5 bytes"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q does not say %q", got, want)
		}
	}
	if strings.Contains(got, "aaa") || !strings.Contains(other, "spec.md") {
		t.Errorf("Tell = %q and %q", got, other)
	}
	for name, want := range map[string]string{"turn-1.txt": first, "turn-2.txt": "short", "spec.md": first} {
		if has, err := os.ReadFile(filepath.Join(f.Path(), name)); err != nil || string(has) != want {
			t.Errorf("%s has %d bytes, %v; want %d", name, len(has), err, len(want))
		}
	}
	if err := f.Remove(); err != nil {
		t.Error(err)
	}
	if left, _ := os.ReadDir(parent); len(left) != 0 {
		t.Errorf("%d folders stay", len(left))
	}
}

// TestTell_AFolderThatCannotBeMade checks that nothing is lost in silence.
func TestTell_AFolderThatCannotBeMade(t *testing.T) {
	f := material.In(filepath.Join(t.TempDir(), "gone"))
	if got, err := f.Tell(material.Piece{Name: "a", Text: strings.Repeat("a", material.Limit+1)}); err == nil || got != "" {
		t.Errorf("Tell = %q, %v; want an error", got, err)
	}
}
