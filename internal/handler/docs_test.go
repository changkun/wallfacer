// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"encoding/json/v2"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// TestDocsTitle holds that the listing and the search call a page the same.
func TestDocsTitle(t *testing.T) {
	t.Parallel()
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

// TestDocsNotFound holds what a page or picture that is not served is answered
// with, one outside the documentation included.
func TestDocsNotFound(t *testing.T) {
	t.Parallel()
	files := fstest.MapFS{
		"secret.md":               {Data: []byte("outside")},
		"secret.png":              {Data: []byte("outside")},
		"docs/guide/page.md":      {Data: []byte("# Page\n")},
		"docs/guide/directory.md": {Mode: fs.ModeDir},
	}
	docs, mux := NewDocs(files), http.NewServeMux()
	mux.HandleFunc("GET /api/docs/{slug...}", docs.GetDoc)
	mux.HandleFunc("GET /api/docs-asset/{path...}", docs.ServeDocAsset)
	for target, code := range map[string]string{
		"/api/docs/guide/gone":            "doc_not_found",
		"/api/docs/guide/directory":       "doc_not_found",
		"/api/docs/..%2Fsecret":           "doc_not_found",
		"/api/docs-asset/guide/gone.png":  "doc_asset_not_found",
		"/api/docs-asset/guide/page.md":   "doc_asset_not_found",
		"/api/docs-asset/..%2Fsecret.png": "doc_asset_not_found",
	} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
		var failure httpjson.ErrorEnvelope
		if err := json.Unmarshal(w.Body.Bytes(), &failure, jsonopt.Read); err != nil || w.Code != http.StatusNotFound || failure.Error.Code != code {
			t.Errorf("GET %s = %d %q, want 404 with the code %s", target, w.Code, w.Body, code)
		}
	}
}
