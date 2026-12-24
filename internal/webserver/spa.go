// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package webserver serves the built frontend embedded in the binary.
package webserver

import (
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// Mount serves the frontend built into frontend/dist of build for every GET
// that mux has no better pattern for: a file of the build, the page for an
// address without a file extension, and 404 for the rest. The page answers
// addresses it does not know as well, because routing is done in the browser.
// page returns the handler that writes it, given the built index.html. Without
// a build nothing is mounted and the error says what is missing.
func Mount(mux *http.ServeMux, build fs.FS, page func(index string) http.HandlerFunc) error {
	dist, err := fs.Sub(build, "frontend/dist")
	if err != nil {
		return fmt.Errorf("frontend: %w", err)
	}
	index, err := fs.ReadFile(dist, "index.html")
	if err != nil {
		return fmt.Errorf("frontend is not built: %w", err)
	}
	servePage := page(string(index))
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" || name == "index.html" {
			servePage(w, r)
			return
		}
		if info, err := fs.Stat(dist, name); err == nil && !info.IsDir() {
			if cache := cacheControl(name); cache != "" {
				w.Header().Set("Cache-Control", cache)
			}
			http.ServeFileFS(w, r, dist, name)
			return
		}
		if path.Ext(name) != "" || inFileDirectory(name) {
			http.NotFound(w, r)
			return
		}
		servePage(w, r)
	})
	return nil
}

// PlainPage is a page for Mount: the built index.html as it is.
func PlainPage(index string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { WritePage(w, index) }
}

// WritePage answers with page. No cache keeps it, so that the next build is
// picked up with the assets it names.
func WritePage(w http.ResponseWriter, page string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(page)) // the browser went away
}

// inFileDirectory reports whether name lies in a directory of the build that
// holds files only, so nothing in it is an address of a page.
func inFileDirectory(name string) bool {
	dir, _, _ := strings.Cut(name, "/")
	return dir == "assets" || dir == "fonts" || dir == "static"
}

// cacheControl returns the Cache-Control value of a file of the build, or ""
// for none. The name of a file in assets/ changes with its content. A font
// keeps its name, and a cached one spares a repeat visit the change of typeface
// while it loads.
func cacheControl(name string) string {
	switch dir, _, _ := strings.Cut(name, "/"); dir {
	case "assets":
		return "public, max-age=31536000, immutable"
	case "fonts":
		return "public, max-age=604800, stale-while-revalidate=86400"
	default:
		return ""
	}
}
