// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// TestDocsTitle holds that the listing and the search call a page the same.
func TestDocsTitle(t *testing.T) {
	files := fstest.MapFS{
		"docs/guide/late.md":   {Data: []byte("<!--" + strings.Repeat("\n", 40) + "-->\n#  A late heading \nneedle\n")},
		"docs/guide/spaced.md": {Data: []byte("# Spaced  \r\nneedle\n")},
		"docs/guide/none.md":   {Data: []byte("needle\n")},
	}
	want := map[string]string{"guide/late": "A late heading", "guide/spaced": "Spaced", "guide/none": "none"}

	w := httptest.NewRecorder()
	NewDocs(files).ListDocs(w, httptest.NewRequest(http.MethodGet, "/api/docs", nil))
	var entries []docEntry
	if err := json.Unmarshal(w.Body.Bytes(), &entries, jsonopt.Read); err != nil {
		t.Fatal(err)
	}
	listed := map[string]string{}
	for _, e := range entries {
		listed[e.Slug] = e.Title
	}
	hits := searchDocs(t, files, "needle")
	if len(hits) != len(want) {
		t.Errorf("%d hits, want %d", len(hits), len(want))
	}
	for _, hit := range hits {
		if listed[hit.Slug] != want[hit.Slug] || hit.Title != want[hit.Slug] {
			t.Errorf("%s is %q in the listing and %q in the search, want %q", hit.Slug, listed[hit.Slug], hit.Title, want[hit.Slug])
		}
	}
}
