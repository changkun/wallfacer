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

// emptyPage is the page of the build that has nothing rendered into it.
const emptyPage = "app.html"

// Mount serves the frontend built into frontend/dist of build for every GET
// that mux has no better pattern for: a file of the build, a page for an
// address without a file extension, and 404 for the rest. The page answers
// addresses it does not know as well, because routing is done in the browser.
//
// The build renders the public pages of the website in advance, index.html for
// "/" and install.html for "/install". With prerendered they are served at
// these addresses. Everything else gets the empty page, so that no visitor sees
// one page for a moment before another replaces it. write sends the page to its
// caller.
//
// Without a build nothing is mounted and the error says what is missing.
func Mount(mux *http.ServeMux, build fs.FS, prerendered bool, write func(w http.ResponseWriter, r *http.Request, page string)) error {
	dist, err := fs.Sub(build, "frontend/dist")
	if err != nil {
		return fmt.Errorf("frontend: %w", err)
	}
	pages, err := readPages(dist)
	if err != nil {
		return fmt.Errorf("frontend is not built: %w", err)
	}
	servePage := func(w http.ResponseWriter, r *http.Request, name string) {
		page, ok := pages[name]
		if !prerendered || !ok {
			page = pages[emptyPage]
		}
		write(w, r, page)
	}
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" {
			name = "index.html"
		}
		if _, ok := pages[name]; ok {
			servePage(w, r, name)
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
		servePage(w, r, name+".html")
	})
	return nil
}

// readPages returns the pages of the build by file name. The empty page has to
// be among them.
func readPages(dist fs.FS) (map[string]string, error) {
	names, err := fs.Glob(dist, "*.html")
	if err != nil {
		return nil, err
	}
	pages := make(map[string]string, len(names))
	for _, name := range append(names, emptyPage) {
		page, err := fs.ReadFile(dist, name)
		if err != nil {
			return nil, err
		}
		pages[name] = string(page)
	}
	return pages, nil
}

// WritePage answers with page and the policy that goes with it. No cache keeps
// it, so that the next build is picked up with the assets it names. Its address
// can hold the server key, so other websites do not get to see it.
func WritePage(w http.ResponseWriter, _ *http.Request, page string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", policyFor(page))
	w.Header().Set("Referrer-Policy", "same-origin")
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
