// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package ansi colours text for a terminal, where a code stays in force until Reset, and
// takes the codes out of text that others wrote for one.
package ansi

import (
	"bytes"
	"io"
	"os"
	"regexp"
	"slices"
)

// ClearScreen empties the screen and puts the cursor in its first corner.
const ClearScreen = "\033[H\033[2J"

// Styles and foreground colours.
const (
	Reset  = "\033[0m"
	Bold   = "\033[1m"
	Dim    = "\033[2m"
	Red    = "\033[31m"
	Green  = "\033[32m"
	Yellow = "\033[33m"
	Blue   = "\033[34m"
	Cyan   = "\033[36m"
	White  = "\033[37m"
	Gray   = "\033[90m"
)

// Terminal reports whether w is a terminal that follows escape codes. A file, a
// pipe and a buffer would keep them as text.
func Terminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok || os.Getenv("TERM") == "dumb" {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// Colour says whether text gets its colour.
type Colour bool

// ColourFor returns the choice for text that goes to w: colour in a terminal,
// unless the user turned it off with NO_COLOR (https://no-color.org).
func ColourFor(w io.Writer) Colour {
	return Colour(os.Getenv("NO_COLOR") == "" && Terminal(w))
}

// Paint returns s with the codes in front and a Reset behind, or s alone.
func (c Colour) Paint(codes, s string) string {
	if !c {
		return s
	}
	return codes + s + Reset
}

// codes are what a program writes to a terminal beside its text: colors and movements of
// the cursor, titles of the window and links, and the short ones.
var codes = regexp.MustCompile(`\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\)|[ -/]*[0-Z\\^-~])`)

// begun is a code of which the end has not been written yet.
var begun = regexp.MustCompile(`\x1b(?:\[[0-?]*[ -/]*|\][^\x07\x1b]*\x1b?|[ -/]*)$`)

// Plain returns s without the codes for a terminal.
func Plain(s string) string { return codes.ReplaceAllString(s, "") }

// PlainWriter passes text on to a writer without the codes for a terminal, also when one
// comes in two pieces. A line that is written over itself, as by a counter of percents,
// becomes one line for each time.
type PlainWriter struct {
	to   io.Writer
	held []byte
}

// NewPlainWriter returns one that writes to w. It is for one goroutine at a time.
func NewPlainWriter(w io.Writer) *PlainWriter { return &PlainWriter{to: w} }

// longest is more than a code can have. A program that never ends one would hold back its
// output for ever.
const longest = 4096

func (p *PlainWriter) Write(b []byte) (int, error) {
	text := slices.Concat(p.held, b)
	p.held = nil
	switch at := begun.FindIndex(text); {
	case at != nil && len(text)-at[0] < longest:
		text, p.held = text[:at[0]], bytes.Clone(text[at[0]:])
	case bytes.HasSuffix(text, []byte("\r")): // the line may end with the next piece
		text, p.held = text[:len(text)-1], []byte("\r")
	}
	text = codes.ReplaceAll(text, nil)
	text = bytes.ReplaceAll(text, []byte("\r\n"), []byte("\n"))
	text = bytes.ReplaceAll(text, []byte("\r"), []byte("\n"))
	if len(text) > 0 {
		if _, err := p.to.Write(text); err != nil {
			return 0, err
		}
	}
	return len(b), nil
}
