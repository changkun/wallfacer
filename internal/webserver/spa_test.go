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

const builtPage = `<!doctype html><div id="app"></div>`

// builtFrontend is a frontend build with one file in each of its directories.
func builtFrontend() fstest.MapFS {
	return fstest.MapFS{
		"frontend/dist/index.html":        {Data: []byte(builtPage)},
		"frontend/dist/manifest.json":     {Data: []byte("{}")},
		"frontend/dist/assets/app.js":     {Data: []byte("console.log('ok')")},
		"frontend/dist/fonts/inter.woff2": {Data: []byte("font bytes")},
		"frontend/dist/static/robots.txt": {Data: []byte("User-agent: *")},
	}
}

// noSubtreeFS is a filesystem that cannot hand out a subtree.
type noSubtreeFS struct{ fstest.MapFS }

func (noSubtreeFS) Sub(string) (fs.FS, error) { return nil, errors.New("no subtree") }

func noSettings(*http.Request) Settings { return Settings{} }

func get(h http.Handler, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

// TestMount_Addresses holds what each kind of address answers and how long a
// cache may keep it.
func TestMount_Addresses(t *testing.T) {
	mux := http.NewServeMux()
	if err := Mount(mux, builtFrontend(), noSettings); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, target string
		status       int
		body         string
		cacheControl string
	}{
		{"the start page", "/", http.StatusOK, builtPage, "no-store"},
		{"the page by its file name", "/index.html", http.StatusOK, builtPage, "no-store"},
		{"a page address", "/docs/guide/usage", http.StatusOK, builtPage, "no-store"},
		{"an unknown page address", "/nope", http.StatusOK, builtPage, "no-store"},
		{"a hashed asset is cached for good", "/assets/app.js", http.StatusOK, "console.log('ok')", "public, max-age=31536000, immutable"},
		{"a font is cached and renewed", "/fonts/inter.woff2", http.StatusOK, "font bytes", "public, max-age=604800, stale-while-revalidate=86400"},
		{"a static file", "/static/robots.txt", http.StatusOK, "User-agent: *", ""},
		{"a file beside the page", "/manifest.json", http.StatusOK, "{}", ""},
		{"a missing asset is not cached", "/assets/gone.js", http.StatusNotFound, "404", ""},
		{"a missing file", "/favicon.ico", http.StatusNotFound, "404", ""},
		{"a directory is not listed", "/assets/", http.StatusNotFound, "404", ""},
		{"a missing file without an extension", "/static/LICENSE", http.StatusNotFound, "404", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := get(mux, tt.target)
			if rec.Code != tt.status || !strings.Contains(rec.Body.String(), tt.body) {
				t.Errorf("GET %s = %d %q, want %d with %q", tt.target, rec.Code, rec.Body.String(), tt.status, tt.body)
			}
			if got := rec.Header().Get("Cache-Control"); got != tt.cacheControl {
				t.Errorf("GET %s: Cache-Control = %q, want %q", tt.target, got, tt.cacheControl)
			}
		})
	}
	if got := get(mux, "/nope").Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Errorf("Content-Type of the page = %q", got)
	}
}

// TestMount_WithoutABuild holds that a missing build is an error and mounts
// nothing.
func TestMount_WithoutABuild(t *testing.T) {
	for name, frontend := range map[string]fs.FS{
		"no page":          fstest.MapFS{"frontend/dist/assets/app.js": {Data: []byte("x")}},
		"empty filesystem": fstest.MapFS{},
		"no subtree":       noSubtreeFS{builtFrontend()},
	} {
		t.Run(name, func(t *testing.T) {
			mux := http.NewServeMux()
			if err := Mount(mux, frontend, noSettings); err == nil {
				t.Error("Mount = nil, want an error")
			}
			for _, target := range []string{"/", "/assets/app.js"} {
				if rec := get(mux, target); rec.Code != http.StatusNotFound {
					t.Errorf("GET %s = %d, want 404 from an empty mux", target, rec.Code)
				}
			}
		})
	}
}

// The settings are a script of the page. Text in them ends neither the string
// nor the script.
func TestMount_TellsThePageItsSettings(t *testing.T) {
	mux := http.NewServeMux()
	build := fstest.MapFS{"frontend/dist/index.html": {Data: []byte("<head></head><body></body>")}}
	err := Mount(mux, build, func(r *http.Request) Settings {
		return Settings{ServerAPIKey: r.URL.Query().Get("key"), Version: `v1"</script><b>`}
	})
	if err != nil {
		t.Fatal(err)
	}
	for target, want := range map[string]string{
		"/board":       `<head><script>window.__WALLFACER__={"version":"v1\"\u003c/script\u003e\u003cb\u003e"};</script></head>`,
		"/board?key=k": `<head><script>window.__WALLFACER__={"serverApiKey":"k","version":"v1\"\u003c/script\u003e\u003cb\u003e"};</script></head>`,
	} {
		if body := get(mux, target).Body.String(); !strings.HasPrefix(body, want) {
			t.Errorf("GET %s = %s, want %s", target, body, want)
		}
	}
}
