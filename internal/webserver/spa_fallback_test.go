// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package webserver

import (
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

const indexPage = `<!doctype html><div id="app"></div>`

// builtFrontend is a frontend build with one file in each mounted directory.
func builtFrontend() fstest.MapFS {
	return fstest.MapFS{
		"frontend/dist/index.html":        {Data: []byte(indexPage)},
		"frontend/dist/assets/app.js":     {Data: []byte("console.log('ok')")},
		"frontend/dist/fonts/inter.woff2": {Data: []byte("font bytes")},
		"frontend/dist/static/robots.txt": {Data: []byte("User-agent: *")},
	}
}

// noSubtreeFS is a filesystem that cannot hand out a subtree.
type noSubtreeFS struct{ fstest.MapFS }

func (noSubtreeFS) Sub(string) (fs.FS, error) { return nil, errors.New("no subtree") }

func get(h http.Handler, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func TestSPA_MountedDirectories(t *testing.T) {
	mux := http.NewServeMux()
	if !MountSPA(mux, builtFrontend()) {
		t.Fatal("MountSPA = false for a complete build")
	}
	tests := []struct {
		name, target string
		status       int
		body         string
		cacheControl string
	}{
		{"a hashed asset is cached for good", "/assets/app.js", http.StatusOK, "console.log('ok')", "public, max-age=31536000, immutable"},
		{"a missing asset is not found and not cached", "/assets/gone.js", http.StatusNotFound, "404", ""},
		{"a font", "/fonts/inter.woff2", http.StatusOK, "font bytes", ""},
		{"a static file", "/static/robots.txt", http.StatusOK, "User-agent: *", ""},
		{"a missing font gets the page", "/fonts/gone.woff2", http.StatusOK, indexPage, "no-store"},
		{"a missing static file gets the page", "/static/gone.txt", http.StatusOK, indexPage, "no-store"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := get(mux, tt.target)
			if rec.Code != tt.status {
				t.Fatalf("status = %d, want %d", rec.Code, tt.status)
			}
			if !strings.Contains(rec.Body.String(), tt.body) {
				t.Errorf("body = %q, want it to contain %q", rec.Body.String(), tt.body)
			}
			if got := rec.Header().Get("Cache-Control"); got != tt.cacheControl {
				t.Errorf("Cache-Control = %q, want %q", got, tt.cacheControl)
			}
		})
	}
}

// TestSPA_FallbackPageIsNeverCached holds that a client-side route gets the
// page as HTML and that no cache keeps it, so a new build is picked up.
func TestSPA_FallbackPageIsNeverCached(t *testing.T) {
	mux := http.NewServeMux()
	SPAFallback(mux, builtFrontend())
	rec := get(mux, "/some/route")
	if rec.Code != http.StatusOK || rec.Body.String() != indexPage {
		t.Fatalf("GET /some/route = %d %q, want 200 and the page", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Errorf("Content-Type = %q", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
}

// TestSPA_NothingMountedWithoutABuild holds that MountSPA reports false and
// registers no route when the frontend is not there to serve.
func TestSPA_NothingMountedWithoutABuild(t *testing.T) {
	tests := []struct {
		name     string
		frontend fs.FS
	}{
		{"no index.html", fstest.MapFS{"frontend/dist/assets/app.js": {Data: []byte("x")}}},
		{"empty filesystem", fstest.MapFS{}},
		{"no subtree", noSubtreeFS{builtFrontend()}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mux := http.NewServeMux()
			if MountSPA(mux, tt.frontend) {
				t.Error("MountSPA = true, want false")
			}
			for _, target := range []string{"/assets/app.js", "/fonts/inter.woff2", "/static/robots.txt"} {
				if rec := get(mux, target); rec.Code != http.StatusNotFound {
					t.Errorf("GET %s = %d, want 404 from an empty mux", target, rec.Code)
				}
			}
		})
	}
}

// TestSPA_FallbackWithoutAPage holds what a client-side route answers when the
// page cannot be read: 500 when the build has none, 404 when there is no build
// directory at all.
func TestSPA_FallbackWithoutAPage(t *testing.T) {
	noPage := http.NewServeMux()
	SPAFallback(noPage, fstest.MapFS{})
	rec := get(noPage, "/board")
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "spa unavailable") {
		t.Errorf("no index.html: %d %q, want 500 spa unavailable", rec.Code, rec.Body.String())
	}

	noBuild := http.NewServeMux()
	SPAFallback(noBuild, noSubtreeFS{builtFrontend()})
	if rec := get(noBuild, "/board"); rec.Code != http.StatusNotFound {
		t.Errorf("no build directory: status = %d, want 404", rec.Code)
	}
}
