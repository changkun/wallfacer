// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package unseen finds the characters that a person who reads a text does not see, or that
// change the order of those around them. A command with one is not what it looks like.
package unseen

import "unicode"

// blank are letters and symbols by their class that are drawn as nothing.
var blank = &unicode.RangeTable{R16: []unicode.Range16{{Lo: 0x2800, Hi: 0x2800, Stride: 1}}}

// emoji only asks for the colored form of the character before it, and many people type it
// without knowing.
const emoji = '\uFE0F'

// In returns the first character of a line that cannot be seen. A space that is not the usual
// one is among them, because a command with it means something else.
func In(line string) (rune, bool) {
	for _, r := range line {
		if r == '\t' || r == emoji {
			continue
		}
		if !unicode.IsPrint(r) || unicode.In(r, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector, blank) {
			return r, true
		}
	}
	return 0, false
}
