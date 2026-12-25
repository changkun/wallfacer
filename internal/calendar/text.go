// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package calendar

import (
	"regexp"
	"strings"

	"golang.org/x/net/html"
	"latere.ai/x/pkg/sanitize"
)

// maxText is how many characters of a description are kept. The text of a series is
// kept with each of its events, and a stranger can have written it.
const maxText = 10_000

// markup finds what only HTML has. An address such as <https://example.com> is none.
var markup = regexp.MustCompile(`(?i)</?(a|b|blockquote|body|br|div|em|font|h[1-6]|hr|html|i|img|li|ol|p|pre|span|strong|table|td|tr|u|ul)(\s[^<>]*)?/?>|&(amp|lt|gt|quot|nbsp|#x?[0-9a-f]+);`)

var emptyLines = regexp.MustCompile(`\n{3,}`)

// PlainText returns the text of a description as a person reads it. Calendars keep it
// as plain text or as HTML, and do not say which.
func PlainText(s string) string { return sanitize.Truncate(wholeText(s), maxText) }

// wholeText is PlainText without its limit.
func wholeText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if markup.MatchString(s) {
		s = withoutMarkup(s)
	}
	lines := strings.Split(strings.ReplaceAll(s, "\u00a0", " "), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " \t")
	}
	s = strings.Trim(strings.Join(lines, "\n"), " \t\n")
	return emptyLines.ReplaceAllString(s, "\n\n")
}

func withoutMarkup(s string) string {
	var w plainWriter
	for z := html.NewTokenizer(strings.NewReader(s)); ; {
		switch z.Next() {
		case html.ErrorToken: // the end, as a string cannot fail
			return w.text.String()
		case html.TextToken:
			if w.hidden == "" {
				w.text.Write(z.Text())
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			raw := string(z.Raw())
			w.begin(z.Token(), raw)
		case html.EndTagToken:
			w.end(z.Token().Data)
		}
	}
}

// plainWriter writes HTML as text.
type plainWriter struct {
	text   strings.Builder
	hidden string // the element that is being left out
	link   string // the address of the link that is being written
	from   int    // where its text begins
}

func (w *plainWriter) begin(t html.Token, raw string) {
	switch t.Data {
	case "style", "script", "head":
		w.hidden = t.Data
	case "br":
		w.text.WriteByte('\n')
	case "p", "h1", "h2", "h3", "h4", "h5", "h6":
		w.lines(2)
	case "div", "tr", "ul", "ol", "table", "blockquote", "pre", "hr":
		w.lines(1)
	case "li":
		w.lines(1)
		w.text.WriteString("- ")
	case "td", "th":
		if s := w.text.String(); s != "" && !strings.HasSuffix(s, "\n") {
			w.text.WriteByte(' ')
		}
	case "a":
		w.link, w.from = "", w.text.Len()
		for _, a := range t.Attr {
			if a.Key == "href" && strings.HasPrefix(a.Val, "http") {
				w.link = a.Val
			}
		}
	default:
		// An address in angle brackets, as people write it in plain text.
		if strings.ContainsAny(t.Data, ":@") {
			w.text.WriteString(raw)
		}
	}
}

func (w *plainWriter) end(tag string) {
	switch tag {
	case w.hidden:
		w.hidden = ""
	case "p", "h1", "h2", "h3", "h4", "h5", "h6":
		w.lines(2)
	case "div", "tr", "ul", "ol", "table", "blockquote", "pre", "li":
		w.lines(1)
	case "a":
		if w.link != "" && !strings.Contains(w.text.String()[w.from:], w.link) {
			w.text.WriteString(" (" + w.link + ")")
		}
		w.link = ""
	}
}

// lines ends the line, and leaves n-1 empty ones, unless there is nothing yet.
func (w *plainWriter) lines(n int) {
	s := w.text.String()
	if strings.TrimSpace(s) == "" {
		return
	}
	for have := len(s) - len(strings.TrimRight(s, "\n")); have < n; have++ {
		w.text.WriteByte('\n')
	}
}
