// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"encoding/json/v2"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

func testDocsFS() fstest.MapFS {
	return fstest.MapFS{
		"docs/guide/automation.md": {Data: []byte(
			"# Automation\n\nEach toggle drives one server-side watcher that promotes backlog tasks.\n")},
		"docs/guide/workspaces.md": {Data: []byte(
			"# Workspaces\n\nA workspace scopes every task to a directory on disk.\n")},
		"docs/internals/architecture.md": {Data: []byte(
			"# Architecture\n\nThe server embeds a watcher engine for automation lifecycles.\n")},
		"docs/guide/images/board.png": {Data: []byte("not markdown")},
	}
}

// searchDocs asks the documentation in files for query.
func searchDocs(t *testing.T, files fs.FS, query string) []docSearchHit {
	t.Helper()
	w := httptest.NewRecorder()
	NewDocs(files).SearchDocs(w, httptest.NewRequest(http.MethodGet, "/api/docs-search?q="+url.QueryEscape(query), nil))
	var hits []docSearchHit
	if err := json.Unmarshal(w.Body.Bytes(), &hits, jsonopt.Read); err != nil || hits == nil || w.Code != http.StatusOK {
		t.Fatalf("search %q: %d %s", query, w.Code, w.Body)
	}
	return hits
}

func TestSearchDocsTitleMatchRanksFirst(t *testing.T) {
	t.Parallel()
	// "automation" matches the title of automation.md AND the body of
	// architecture.md; the title hit must come first.
	hits := searchDocs(t, testDocsFS(), "automation")
	if len(hits) < 2 {
		t.Fatalf("want >=2 hits, got %d: %+v", len(hits), hits)
	}
	if hits[0].Slug != "guide/automation" {
		t.Errorf("title match should rank first, got slug %q", hits[0].Slug)
	}
	foundArch := false
	for _, h := range hits {
		if h.Slug == "internals/architecture" {
			foundArch = true
		}
	}
	if !foundArch {
		t.Errorf("body match internals/architecture missing from %+v", hits)
	}
}

// TestSearchDocs_ShortText checks that a few letters are not found in the middle of a word.
func TestSearchDocs_ShortText(t *testing.T) {
	t.Parallel()
	for query, want := range map[string]string{"er": "", "sco": "guide/workspaces"} {
		var got string
		for _, h := range searchDocs(t, testDocsFS(), query) {
			got += h.Slug
		}
		if got != want {
			t.Errorf("%q finds %q, want %q", query, got, want)
		}
	}
}

func TestSearchDocsBodyOnlyMatch(t *testing.T) {
	t.Parallel()
	// "directory" appears only in the body of workspaces.md, never a title.
	hits := searchDocs(t, testDocsFS(), "directory")
	if len(hits) != 1 {
		t.Fatalf("want 1 hit, got %d: %+v", len(hits), hits)
	}
	if hits[0].Slug != "guide/workspaces" {
		t.Errorf("got slug %q, want guide/workspaces", hits[0].Slug)
	}
	if hits[0].Title != "Workspaces" {
		t.Errorf("got title %q, want Workspaces", hits[0].Title)
	}
	if hits[0].Snippet == "" {
		t.Error("body match should carry a context snippet")
	}
}

func TestSearchDocsExcerptIsReadable(t *testing.T) {
	t.Parallel()
	page := "# Page\n\n" + strings.Repeat("Unbelievable words stand before it. ", 4) +
		"\n\n### The tab\n\n- **Theme**: a `needle` in\n  a list of things.\n\n" + strings.Repeat("Unbelievable words come after it. ", 4)
	hits := searchDocs(t, fstest.MapFS{"docs/guide/page.md": {Data: []byte(page)}}, "needle")
	const want = "… before it. Unbelievable words stand before it. The tab Theme: a needle in a list of things. Unbelievable words come after it. Unbelievable …"
	if len(hits) != 1 || hits[0].Snippet != want {
		t.Errorf("hits = %+v, want one with %q", hits, want)
	}
}

// TestSearchDocsReadsNoMarkdown has the page in excerpts as it reads, and finds what is only
// seen there. An address and the source of a diagram are not seen.
func TestSearchDocsReadsNoMarkdown(t *testing.T) {
	t.Parallel()
	page := "# Keys\n\nThe [keys](keys.md#all) of **every** *page*, `a|b` and [the `rest`](https://example.com/hidden).\n\n" +
		"| Key | What it does |\n|:---|---|\n| `c` | opens the [chat](chat.md) |\n| `a \\| b` | either |\n\n> 1. Press `x`.\n\n---\n\n" +
		"```mermaid\nflowchart LR\n  A[\"Drawn<br/>here\"] --> B\n```\n\n```bash\n# comment\nwallfacer run | less\n```\n"
	files := fstest.MapFS{"docs/guide/keys.md": {Data: []byte(page)}}
	const lead = "The keys of every page, a|b and the rest."
	const all = lead + " Key · What it does c · opens the chat a | b · either 1. Press x. # comment wallfacer run | less"
	for query, want := range map[string]string{
		"keys":              lead, // in the title
		"opens the chat":    "Keys " + all,
		"every page":        "Keys " + all,
		"wallfacer run | l": "Keys " + all,
		"hidden":            "",
		"flowchart":         "",
	} {
		hits := searchDocs(t, files, query)
		switch {
		case want == "" && len(hits) == 0:
		case len(hits) != 1:
			t.Errorf("%q finds %+v", query, hits)
		default:
			got := strings.TrimSuffix(strings.TrimPrefix(hits[0].Snippet, "… "), " …")
			if want == "" || !strings.Contains(want, got) || query == "keys" && got != want || query != "keys" && !strings.Contains(got, query) {
				t.Errorf("%q has the excerpt %q", query, hits[0].Snippet)
			}
		}
	}
}

func TestSearchDocsShortQueryFindsNothing(t *testing.T) {
	t.Parallel()
	for _, query := range []string{"a", "   ", ""} {
		if hits := searchDocs(t, testDocsFS(), query); len(hits) != 0 {
			t.Errorf("search %q found %+v", query, hits)
		}
	}
}

func TestSearchDocsCaseInsensitive(t *testing.T) {
	t.Parallel()
	if hits := searchDocs(t, testDocsFS(), "WORKSPACE"); len(hits) == 0 {
		t.Error("search should be case-insensitive")
	}
}

func TestSearchDocsReturnsTwentyAtMost(t *testing.T) {
	t.Parallel()
	files := fstest.MapFS{}
	for i := range 25 {
		files[fmt.Sprintf("docs/guide/page-%02d.md", i)] = &fstest.MapFile{Data: []byte("# Page\n\nThe needle.\n")}
	}
	if hits := searchDocs(t, files, "needle"); len(hits) != 20 {
		t.Errorf("%d hits, want 20", len(hits))
	}
}
