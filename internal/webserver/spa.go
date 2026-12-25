// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package webserver serves the built frontend embedded in the binary.
package webserver

import (
	"encoding/json/v2"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// Mount serves the frontend built into frontend/dist of build for every GET
// that mux has no better pattern for: a file of the build, the page for an
// address without a file extension, and 404 for the rest. The page answers
// addresses it does not know as well, because routing is done in the browser.
// settings returns what the page is told by the one who serves it.
//
// Without a build nothing is mounted and the error says what is missing.
func Mount(mux *http.ServeMux, build fs.FS, settings func(r *http.Request) Settings) error {
	dist, err := fs.Sub(build, "frontend/dist")
	if err != nil {
		return fmt.Errorf("frontend: %w", err)
	}
	page, err := fs.ReadFile(dist, "index.html")
	if err != nil {
		return fmt.Errorf("frontend is not built: %w", err)
	}
	write := func(w http.ResponseWriter, r *http.Request) {
		text, err := configured(string(page), settings(r))
		if err != nil {
			failure.Internal.AnswerStranger(w, r, err)
			return
		}
		writePage(w, text)
	}
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" || name == "index.html" {
			write(w, r)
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
		write(w, r)
	})
	return nil
}

// Settings are what the console learns from the page itself, before it asks for
// anything. It finds them as window.__WALLFACER__.
type Settings struct {
	// ServerAPIKey opens the API of a server that runs agents.
	ServerAPIKey string `json:"serverApiKey,omitempty"`
	// Server is set on the server where people meet, whose pages are others.
	Server  bool   `json:"server,omitzero"`
	Version string `json:"version"` // of the program, empty in a development build
}

func configured(page string, settings Settings) (string, error) {
	text, err := json.Marshal(settings, jsonopt.Write)
	if err != nil {
		return "", fmt.Errorf("write the settings into the page: %w", err)
	}
	return strings.Replace(page, "</head>", "<script>window.__WALLFACER__="+string(text)+";</script></head>", 1), nil
}

// writePage answers with page and the policy that goes with it. No cache keeps
// it, so that the next build is picked up with the assets it names. Its address
// can hold a secret, such as the server key or that of an invitation, so other
// websites do not get to see it.
func writePage(w http.ResponseWriter, page string) {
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
