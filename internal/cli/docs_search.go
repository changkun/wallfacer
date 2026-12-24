// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"io/fs"
	"strings"
	"unicode"
	"unicode/utf8"
)

// DocSearchHit is a single docs-search result: the doc slug, its title, and a
// context snippet around the match for display in the command palette.
type DocSearchHit struct {
	Slug    string `json:"slug"`
	Title   string `json:"title"`
	Snippet string `json:"snippet"`
}

// docSearchRoots are the embedded markdown trees the search scans.
var docSearchRoots = []string{"docs/guide", "docs/internals"}

// searchDocs scans the embedded markdown docs for a case-insensitive match of
// query in each doc's title or body and returns up to limit hits. Title matches
// rank ahead of body-only matches so the most relevant page surfaces first.
// Returns nil for queries shorter than two characters.
func searchDocs(docsFS fs.FS, query string, limit int) []DocSearchHit {
	q := strings.TrimSpace(query)
	if len(q) < 2 {
		return nil
	}

	var titleHits, bodyHits []DocSearchHit
	for _, root := range docSearchRoots {
		entries, err := fs.ReadDir(docsFS, root)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
				continue
			}
			full := root + "/" + e.Name()
			data, err := fs.ReadFile(docsFS, full)
			if err != nil {
				continue
			}
			body := string(data)
			title := docTitle(body, strings.TrimSuffix(e.Name(), ".md"))
			slug := strings.TrimPrefix(strings.TrimSuffix(full, ".md"), "docs/")

			if _, _, ok := indexFold(title, q); ok {
				titleHits = append(titleHits, DocSearchHit{Slug: slug, Title: title, Snippet: leadSnippet(body)})
				continue
			}
			if start, end, ok := indexFold(body, q); ok {
				bodyHits = append(bodyHits, DocSearchHit{Slug: slug, Title: title, Snippet: snippetAround(body, start, end)})
			}
		}
	}

	hits := make([]DocSearchHit, 0, len(titleHits)+len(bodyHits))
	hits = append(hits, titleHits...)
	hits = append(hits, bodyHits...)
	if limit > 0 && len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}

// docTitle returns the first "# " heading in body, or fallback if none.
func docTitle(body, fallback string) string {
	for _, line := range strings.SplitN(body, "\n", 30) {
		if t, ok := strings.CutPrefix(line, "# "); ok {
			return strings.TrimSpace(t)
		}
	}
	return fallback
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

// snippetAround returns a whitespace-collapsed context window around the match
// at the bytes from matchStart to matchEnd, with ellipses when truncated.
func snippetAround(body string, matchStart, matchEnd int) string {
	const radius = 70
	start := max(matchStart-radius, 0)
	end := min(matchEnd+radius, len(body))
	frag := strings.Join(strings.Fields(body[start:end]), " ")
	frag = strings.ToValidUTF8(frag, "")
	if start > 0 {
		frag = "… " + frag
	}
	if end < len(body) {
		frag += " …"
	}
	return frag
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
