// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package ansi

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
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

func TestPlain(t *testing.T) {
	for coded, want := range map[string]string{
		"\x1b[32m➜\x1b[39m  Local: \x1b[1mhttp://localhost:5173/\x1b[22m": "➜  Local: http://localhost:5173/",
		"\x1b[2J\x1b[3J\x1b[Hready":                                       "ready",
		"\x1b]0;a title\x07text":                                          "text",
		"\x1b]8;;http://a\x1b\\link\x1b]8;;\x1b\\":                        "link",
		"\x1b[38;5;208mdeep\x1b[0m":                                       "deep",
		"\x1b(B\x1b7\x1b=text\x1b8":                                       "text",
		"a [1m] b":                                                        "a [1m] b",
	} {
		if got := Plain(coded); got != want {
			t.Errorf("%q: %q, want %q", coded, got, want)
		}
	}
}

func TestPlainWriter_WhereverTheTextIsCut(t *testing.T) {
	const coded, want = "\x1b[32mone\x1b[0m\r\n10%\r20%\r\n\x1b]0;title\x1b\\two\n", "one\n10%\n20%\ntwo\n"
	for cut := range len(coded) {
		var out strings.Builder
		w := NewPlainWriter(&out)
		for _, piece := range []string{coded[:cut], coded[cut:]} {
			if n, err := w.Write([]byte(piece)); err != nil || n != len(piece) {
				t.Fatalf("wrote %d of %d bytes: %v", n, len(piece), err)
			}
		}
		if out.String() != want {
			t.Errorf("cut after %d bytes: %q, want %q", cut, out.String(), want)
		}
	}
}

func TestPlainWriter_PassesOnACodeThatNeverEnds(t *testing.T) {
	var out strings.Builder
	w := NewPlainWriter(&out)
	for _, piece := range []string{"\x1b]", strings.Repeat("x", longest), "said"} {
		if _, err := w.Write([]byte(piece)); err != nil {
			t.Fatal(err)
		}
	}
	if !strings.HasSuffix(out.String(), "xsaid") {
		t.Errorf("passed on %d bytes", out.Len())
	}
}
