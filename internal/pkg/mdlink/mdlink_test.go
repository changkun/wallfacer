// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package mdlink

import (
	"strings"
	"testing"
)

// rewritten gives every link the destination NEW.
func rewritten(text string) string {
	return Rewrite(text, func(string) string { return "NEW" })
}

// TestRewrite_Links changes what Markdown reads as a link, and only its destination.
func TestRewrite_Links(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, text, want string }{
		{"a link", "See [the spec](a.md).", "See [the spec](NEW)."},
		{"two in a line", "[a](a.md)[b](b.md)", "[a](NEW)[b](NEW)"},
		{"an image that is a link", "[![x](x.png)](a.md)", "[![x](NEW)](NEW)"},
		{"a title", `[a](a.md "The (old) spec") [a](a.md 'x')`, `[a](NEW "The (old) spec") [a](NEW 'x')`},
		{"a space in the name", "[a](<my spec.md>)", "[a](<NEW>)"},
		{"parentheses in the name", "([a](a(1).md))", "([a](NEW))"},
		{"text over two lines", "the [hosted\nexecutor](a.md)", "the [hosted\nexecutor](NEW)"},
		{"brackets and code in the text", "[a [b] `c]`](a.md)", "[a [b] `c]`](NEW)"},
		{"a reference", "[a][1]\n\n[1]: a.md \"A\"\n[two]: <b.md>\n", "[a][1]\n\n[1]: NEW \"A\"\n[two]: <NEW>\n"},
		{"a row of a table", "| [a](a.md) | `x | y |\n| [b](b.md) | z` |", "| [a](NEW) | `x | y |\n| [b](NEW) | z` |"},
		{"a quote", "> - [a](a.md)\n> [b](b.md)", "> - [a](NEW)\n> [b](NEW)"},
		{"a paragraph of a list item", "1. one\n\n    [a](a.md)\n\n- two\n\n  - [b](b.md)", "1. one\n\n    [a](NEW)\n\n- two\n\n  - [b](NEW)"},
		{"an indented line of a paragraph", "text\n     [a](a.md)", "text\n     [a](NEW)"},
		{"after a block of code", "```\nx\n```\n[a](a.md)", "```\nx\n```\n[a](NEW)"},
		{"after a quote with an open block", "> ```\n> x\n\n[a](a.md)", "> ```\n> x\n\n[a](NEW)"},
		{"after a lone backtick", "a ` b [a](a.md)\n\nc ` d", "a ` b [a](NEW)\n\nc ` d"},
		{"lines of Windows", "---\r\nx: 1\r\n---\r\n\r\n```\r\nx\r\n```\r\n[a](a.md)\r\n[1]: a.md\r\n", "---\r\nx: 1\r\n---\r\n\r\n```\r\nx\r\n```\r\n[a](NEW)\r\n[1]: NEW\r\n"},
		{"a rule in place of a header", "---\n[a](a.md)", "---\n[a](NEW)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := rewritten(tc.text); got != tc.want {
				t.Errorf("Rewrite(%q)\n got %q\nwant %q", tc.text, got, tc.want)
			}
		})
	}
}

// TestRewrite_LeavesOtherText keeps what only looks like a link.
func TestRewrite_LeavesOtherText(t *testing.T) {
	t.Parallel()
	for name, text := range map[string]string{
		"a block of code":             "```md\n[a](a.md)\n```",
		"a block that holds a fence":  "````\n```\n[a](a.md)\n```\n````",
		"a block of tildes":           "~~~\n```\n[a](a.md)\n~~~",
		"a block that is not closed":  "```\n\n[a](a.md)",
		"a block in a list":           "- one\n\n  ```\n  [a](a.md)\n  ```",
		"a block that begins an item": "- ```\n  [a](a.md)\n  ```",
		"an indented block":           "text\n\n    [a](a.md)\n\n    [b](b.md)",
		"an indented block in a list": "- one\n\n      [a](a.md)",
		"an indented block after one": "- one\n\ntext\n\n    [a](a.md)",
		"a span of code":              "`[a](a.md)` and ``[b](b.md) ` ``",
		"a span over two lines":       "`one\n[a](a.md)`",
		"an escaped bracket":          `\[a](a.md) [a\](a.md)`,
		"no opening bracket":          "[a\n\nb](a.md)",
		"a footnote":                  "[^1]: a.md",
		"a header":                    "---\ntitle: \"[a](a.md)\"\n---\n",
		"brackets without a link":     "[a] (a.md) [b]() f(a)[0]",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := rewritten(text); got != text {
				t.Errorf("Rewrite(%q) = %q, want no change", text, got)
			}
		})
	}
}

// TestRewrite_AsksInOrder names each destination as it is written, from the first to the last.
func TestRewrite_AsksInOrder(t *testing.T) {
	t.Parallel()
	var asked []string
	Rewrite("[a](a.md#x) [b]\n\n[b]: <b c.md>\n\n![c](c.png)", func(destination string) string {
		asked = append(asked, destination)
		return destination
	})
	if got := strings.Join(asked, "|"); got != "a.md#x|b c.md|c.png" {
		t.Errorf("asked about %q", got)
	}
}
