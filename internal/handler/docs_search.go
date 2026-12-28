// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"io/fs"
	"net/http"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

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
			data, err := fs.ReadFile(d.files, dir+"/"+name+".md")
			if err != nil {
				continue
			}
			body := string(data)
			title := docTitle(body, name)
			slug := tree.category + "/" + name

			if _, _, ok := indexFold(title, q); ok {
				titleHits = append(titleHits, docSearchHit{Slug: slug, Title: title, Snippet: leadSnippet(body)})
				continue
			}
			if start, end, ok := indexFold(body, q); ok {
				bodyHits = append(bodyHits, docSearchHit{Slug: slug, Title: title, Snippet: snippetAround(body, start, end)})
			}
		}
	}

	hits := append(append([]docSearchHit{}, titleHits...), bodyHits...)
	return hits[:min(docSearchLimit, len(hits))]
}

// indexFold finds the first place where text holds query, ignoring case, and
// returns its byte range in text. A letter and its lowercase form can differ in
// length, so a place found in lowercased text is not one in text.
func indexFold(text, query string) (start, end int, ok bool) {
	for start := range text {
		if n, ok := prefixFold(text[start:], query); ok {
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

// markdownMarks takes the marks of bold text and code out of an excerpt.
var markdownMarks = strings.NewReplacer("**", "", "`", "")

// snippetAround returns the text around the match at the bytes from matchStart
// to matchEnd, on one line and in whole words, with an ellipsis where the page
// goes on. The marks of Markdown are left out.
func snippetAround(body string, matchStart, matchEnd int) string {
	const radius = 70
	const blank = " \n\t"
	start, before := max(matchStart-radius, 0), ""
	if start > 0 {
		before = "… "
		if i := strings.IndexAny(body[start:matchStart], blank); i >= 0 {
			start += i
		}
	}
	end, after := min(matchEnd+radius, len(body)), ""
	if end < len(body) {
		after = " …"
		if i := strings.LastIndexAny(body[matchEnd:end], blank); i >= 0 {
			end = matchEnd + i
		}
	}
	words := slices.DeleteFunc(strings.Fields(body[start:end]), func(word string) bool {
		return strings.Trim(word, "#|-") == "" // of a heading, a table or a list
	})
	text := markdownMarks.Replace(strings.Join(words, " "))
	return before + strings.ToValidUTF8(text, "") + after
}

// leadSnippet returns the first paragraph of meaningful text (skipping the
// title heading and blank lines), used for title matches that have no in-body
// match offset to anchor on.
func leadSnippet(body string) string {
	for line := range strings.SplitSeq(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if len(line) > 160 {
			line = strings.ToValidUTF8(line[:160], "") + " …"
		}
		return line
	}
	return ""
}
