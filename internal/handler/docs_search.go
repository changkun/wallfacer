// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"io/fs"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"latere.ai/x/wallfacer/internal/pkg/headline"
	"latere.ai/x/wallfacer/internal/pkg/wordplace"
	"latere.ai/x/wallfacer/internal/reply"
)

// docSearchHit is a page that a search of the docs found, with an excerpt
// around the match.
//
//ts:export DocSearchHit
type docSearchHit struct {
	Slug    string `json:"slug"`
	Title   string `json:"title"`
	Snippet string `json:"snippet"`
}

// docSearchLimit is how many hits a search returns at most.
const docSearchLimit = 20

// SearchDocs answers a search over the titles and the text of all pages.
func (d *Docs) SearchDocs(w http.ResponseWriter, r *http.Request) {
	reply.JSON(w, http.StatusOK, d.search(r.URL.Query().Get("q")))
}

// search returns the pages that hold query in any case, the ones with it in
// their title first. A query under two bytes finds nothing.
func (d *Docs) search(query string) []docSearchHit {
	q := strings.TrimSpace(query)
	if len(q) < 2 {
		return []docSearchHit{}
	}

	var titleHits, bodyHits []docSearchHit
	for _, tree := range docTrees {
		dir := "docs/" + tree.category
		for _, name := range d.pages(dir) {
			if tree.sections && name == tree.index {
				continue // it repeats what the pages are about
			}
			data, err := fs.ReadFile(d.files, dir+"/"+name+".md")
			if err != nil {
				continue
			}
			title := docTitle(string(data), name)
			text, lead := readable(string(data))
			slug := tree.category + "/" + name

			if _, _, ok := indexFold(title, q); ok {
				titleHits = append(titleHits, docSearchHit{Slug: slug, Title: title, Snippet: shortened(lead)})
				continue
			}
			if start, end, ok := indexFold(text, q); ok {
				bodyHits = append(bodyHits, docSearchHit{Slug: slug, Title: title, Snippet: snippetAround(text, start, end)})
			}
		}
	}

	hits := append(append([]docSearchHit{}, titleHits...), bodyHits...)
	return hits[:min(docSearchLimit, len(hits))]
}

// indexFold finds the first place where query is found in text, ignoring case, and
// returns its byte range in text. A letter and its lowercase form can differ in
// length, so a place found in lowercased text is not one in text.
func indexFold(text, query string) (start, end int, ok bool) {
	for start := range text {
		if n, ok := prefixFold(text[start:], query); ok && wordplace.Counts(text, start, query) {
			return start, start + n, true
		}
	}
	return 0, 0, false
}

// prefixFold reports whether text starts with prefix, ignoring case, and the
// bytes that prefix takes up in text.
func prefixFold(text, prefix string) (n int, ok bool) {
	for _, want := range prefix {
		got, size := utf8.DecodeRuneInString(text[n:])
		if size == 0 || unicode.ToLower(got) != unicode.ToLower(want) {
			return 0, false
		}
		n += size
	}
	return n, true
}

// readable returns a page as text without the marks of Markdown, which is what a person searches
// and what the excerpts are cut from. Each paragraph, entry of a list and row of a table is a
// line. lead is the first one that is no heading. The source of a diagram is left out.
func readable(page string) (text, lead string) {
	var lines []string
	inCode, inDiagram := false, false
	for line := range strings.SplitSeq(page, "\n") {
		line = strings.TrimSpace(line)
		if language, isFence := strings.CutPrefix(line, "```"); isFence {
			inCode = !inCode
			inDiagram = inCode && language == "mermaid"
			continue
		}
		if inDiagram {
			continue
		}
		isHeading := !inCode && strings.HasPrefix(line, "#")
		if !inCode {
			line = unmarked(line)
		}
		if line == "" {
			continue
		}
		if lead == "" && !isHeading {
			lead = line
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n"), lead
}

// lineMark begins a heading, a quotation or an entry of a list.
var lineMark = regexp.MustCompile(`^(?:(?:#+|[->*+])\s+)+`)

// unmarked is a line of a page as it reads. The cells of a table have a point between them, and
// the line below its head, like one that only divides, is empty.
func unmarked(line string) string {
	if strings.Trim(line, "|:-*_ ") == "" {
		return ""
	}
	if !strings.HasPrefix(line, "|") {
		return headline.Plain(lineMark.ReplaceAllString(line, ""))
	}
	const pipe = "\x00"
	cells := strings.Split(strings.Trim(strings.ReplaceAll(line, `\|`, pipe), "|"), "|")
	for i, cell := range cells {
		cells[i] = headline.Plain(strings.TrimSpace(cell))
	}
	return strings.ReplaceAll(strings.Join(slices.DeleteFunc(cells, func(cell string) bool { return cell == "" }), " · "), pipe, "|")
}

// snippetAround returns the part of a text around the match at the bytes from matchStart
// to matchEnd, on one line and in whole words, with an ellipsis where the text goes on.
func snippetAround(text string, matchStart, matchEnd int) string {
	const radius = 70
	const blank = " \n\t"
	start, before := max(matchStart-radius, 0), ""
	if start > 0 {
		before = "… "
		if i := strings.IndexAny(text[start:matchStart], blank); i >= 0 {
			start += i
		}
	}
	end, after := min(matchEnd+radius, len(text)), ""
	if end < len(text) {
		after = " …"
		if i := strings.LastIndexAny(text[matchEnd:end], blank); i >= 0 {
			end = matchEnd + i
		}
	}
	return before + strings.ToValidUTF8(strings.Join(strings.Fields(text[start:end]), " "), "") + after
}

// shortened is a line as long as an excerpt.
func shortened(line string) string {
	if len(line) <= 160 {
		return line
	}
	return strings.ToValidUTF8(line[:160], "") + " …"
}
