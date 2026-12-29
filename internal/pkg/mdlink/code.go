// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package mdlink

import (
	"bytes"
	"regexp"
	"strings"
)

var (
	quoteRe = regexp.MustCompile(`^(?: {0,3}> ?)+`)
	itemRe  = regexp.MustCompile(`^(?:[-*+]|\d{1,9}[.)])(?:[ \t]{1,4}|$)`)
	fenceRe = regexp.MustCompile("^(?:`{3,}|~{3,})")
	// aloneRe begins a line that belongs to no paragraph: a heading or the row of a table.
	aloneRe = regexp.MustCompile(`^(?:#{1,6}(?:\s|$)|\|)`)
)

// withoutCode returns the text with other characters in place of what Markdown does not read as
// such: blocks and spans of code, the YAML header, and characters behind a backslash. Every
// other byte stays at its place.
func withoutCode(text string) string {
	b := blanker{out: []byte(text)}
	at := headerLen(text)
	b.hide(0, at)
	b.paragraph = at
	for at < len(text) {
		end := len(text)
		if i := strings.IndexByte(text[at:], '\n'); i >= 0 {
			end = at + i + 1
		}
		b.line(at, end)
		at = end
	}
	b.endParagraph(at)
	return string(b.out)
}

// headerLen is the length of the YAML header that the text begins with.
func headerLen(text string) int {
	first, _, _ := strings.Cut(text, "\n")
	if strings.TrimRight(first, "\r") != "---" {
		return 0
	}
	at := len(first)
	for at < len(text) {
		line, _, _ := strings.Cut(text[at+1:], "\n")
		at += 1 + len(line)
		if strings.TrimRight(line, "\r") == "---" {
			return min(at, len(text))
		}
	}
	return 0
}

// A blanker goes through a text line by line.
type blanker struct {
	out       []byte
	paragraph int    // where the paragraph began that the line belongs to
	apart     bool   // no paragraph goes on in this line
	quote     int    // how deep the line is in quotes
	items     []int  // the columns at which the text of the open list items begins
	fence     string // what opened the block of code the line is in
}

// hide replaces what is between two places and keeps the lines apart.
func (b *blanker) hide(from, to int) {
	for i := from; i < to; i++ {
		if b.out[i] != '\n' && b.out[i] != '\r' {
			b.out[i] = ' '
		}
	}
}

func (b *blanker) line(from, to int) {
	line := strings.TrimRight(string(b.out[from:to]), "\r\n")
	quote := quoteRe.FindString(line)
	if depth := strings.Count(quote, ">"); depth != b.quote {
		// Text without its mark goes on with the paragraph of the quote, and code does not.
		if depth > b.quote || b.fence != "" {
			b.endParagraph(from)
			b.apart = true
		}
		b.quote, b.fence, b.items = depth, "", nil
	}
	body := strings.TrimLeft(line[len(quote):], " \t")
	column := width(line[len(quote) : len(line)-len(body)])

	if b.fence != "" {
		if strings.HasPrefix(body, b.fence) && strings.Trim(body, b.fence[:1]+" \t") == "" {
			b.fence = ""
		}
		b.code(from, to)
		return
	}
	if body == "" {
		b.endParagraph(from)
		b.apart = true
		return
	}
	if b.apart {
		b.leaveItems(column)
		if column-b.inItem() >= 4 {
			b.code(from, to)
			return
		}
	}
	for marker := itemRe.FindString(body); marker != ""; marker = itemRe.FindString(body) {
		b.endParagraph(from)
		b.leaveItems(column)
		column += width(marker)
		b.items = append(b.items, column)
		body = body[len(marker):]
	}
	if fence := fenceRe.FindString(body); fence != "" && (fence[0] == '~' || !strings.Contains(body[len(fence):], "`")) {
		b.fence = fence
		b.code(from, to)
		return
	}
	if b.apart = aloneRe.MatchString(body); b.apart {
		b.endParagraph(from)
		b.endParagraph(to)
	}
}

// code hides a line of a block of code.
func (b *blanker) code(from, to int) {
	b.endParagraph(from)
	b.hide(from, to)
	b.paragraph = to
	b.apart = true
}

// leaveItems closes the list items whose text begins after the column.
func (b *blanker) leaveItems(column int) {
	for len(b.items) > 0 && b.inItem() > column {
		b.items = b.items[:len(b.items)-1]
	}
}

// inItem is the column at which the text of the innermost list item begins.
func (b *blanker) inItem() int {
	if len(b.items) == 0 {
		return 0
	}
	return b.items[len(b.items)-1]
}

// endParagraph replaces the spans of code and the escaped characters of the paragraph that ends
// at a place, where the next one begins.
func (b *blanker) endParagraph(end int) {
	text := b.out[b.paragraph:end]
	b.paragraph = end
	for i := 0; i < len(text); {
		switch {
		case text[i] == '\\' && i+1 < len(text) && isPunctuation(text[i+1]):
			text[i], text[i+1] = 'x', 'x'
			i += 2
		case text[i] == '`':
			i = hideSpan(text, i)
		default:
			i++
		}
	}
}

// hideSpan replaces the span of code that the backticks at a place open, if as many close it. It
// returns the place after what it has looked at.
func hideSpan(text []byte, from int) int {
	ticks := ticksAt(text, from)
	for i := from + ticks; i < len(text); {
		n := ticksAt(text, i)
		if n == ticks {
			for j := from; j < i+n; j++ {
				if text[j] != '\n' && text[j] != '\r' {
					text[j] = 'x'
				}
			}
			return i + n
		}
		i += max(n, 1)
	}
	return from + ticks
}

func ticksAt(text []byte, at int) int {
	return len(text[at:]) - len(bytes.TrimLeft(text[at:], "`"))
}

func isPunctuation(c byte) bool {
	return c > ' ' && c < 0x7f && (c < '0' || c > '9') && (c|0x20 < 'a' || c|0x20 > 'z')
}

// width is the number of columns that white space takes, with a tab as four.
func width(space string) int {
	return len(space) + 3*strings.Count(space, "\t")
}
