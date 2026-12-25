// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package ansi colours text for a terminal. A code stays in force until Reset.
package ansi

import (
	"io"
	"os"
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
