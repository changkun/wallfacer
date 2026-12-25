// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package ansi

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestPaint_OnlyWithColour(t *testing.T) {
	if got := Colour(false).Paint(Red, "x"); got != "x" {
		t.Errorf("without colour = %q", got)
	}
	if got := Colour(true).Paint(Red+Bold, "x"); got != Red+Bold+"x"+Reset {
		t.Errorf("with colour = %q", got)
	}
}

func TestColourFor_NotInAFileOrABuffer(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	f, err := os.Create(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if ColourFor(f) || ColourFor(&bytes.Buffer{}) {
		t.Error("a file or a buffer gets colour")
	}
}
