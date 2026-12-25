// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"latere.ai/x/pkg/httpjson"
)

// artifactContentTypes whitelists the web content types Wallfacer serves from a
// workspace artifacts directory. Anything outside this set (source files,
// archives, binaries) is treated as not-found, so the directory cannot be used
// to read arbitrary repository files and no response is ever MIME-sniffed.
var artifactContentTypes = map[string]string{
	".html":        "text/html; charset=utf-8",
	".htm":         "text/html; charset=utf-8",
	".css":         "text/css; charset=utf-8",
	".js":          "text/javascript; charset=utf-8",
	".mjs":         "text/javascript; charset=utf-8",
	".json":        "application/json; charset=utf-8",
	".map":         "application/json; charset=utf-8",
	".svg":         "image/svg+xml",
	".png":         "image/png",
	".jpg":         "image/jpeg",
	".jpeg":        "image/jpeg",
	".gif":         "image/gif",
	".webp":        "image/webp",
	".avif":        "image/avif",
	".ico":         "image/x-icon",
	".woff":        "font/woff",
	".woff2":       "font/woff2",
	".ttf":         "font/ttf",
	".otf":         "font/otf",
	".txt":         "text/plain; charset=utf-8",
	".xml":         "application/xml; charset=utf-8",
	".webmanifest": "application/manifest+json",
}

// artifactContentType returns the whitelisted content type for a file name and
// whether the extension is servable at all.
func artifactContentType(name string) (string, bool) {
	ct, ok := artifactContentTypes[strings.ToLower(filepath.Ext(name))]
	return ct, ok
}

// artifactPolicy goes with every artifact. The sandbox takes the origin of the
// console away from the page, in the frame as well as in a tab of its own, so
// its scripts can neither read an answer of the API nor the key in the page of
// the console, and the API refuses what they send. A window that the page opens
// is not bound by the sandbox, or a link to another website would open a broken
// one; an artifact in such a window brings this policy with it again.
const artifactPolicy = "sandbox allow-scripts allow-forms allow-modals allow-downloads allow-popups allow-popups-to-escape-sandbox"

// artifactsRoot resolves the artifacts directory for the active workspace.
// Artifacts are served from the first configured workspace folder only, which
// is where chat and spec agents write (their CWD is workspaces[0]); this keeps
// a path unambiguous even when a multi-folder workspace holds the same file
// name twice. Returns "" when no workspace is active.
func (h *Handler) artifactsRoot(ctx context.Context) string {
	ws := h.visibleWorkspaces(ctx)
	if len(ws) == 0 {
		return ""
	}
	return filepath.Join(ws[0], "artifacts")
}

// ArtifactInfo describes one static artifact for the gallery listing.
//
//ts:export ArtifactInfo
type ArtifactInfo struct {
	Name     string    `json:"name"`     // base file name
	Path     string    `json:"path"`     // slash path relative to the artifacts dir
	URL      string    `json:"url"`      // address to open, good for some hours: /artifact/<ticket>/<path>
	Size     int64     `json:"size"`     // bytes
	Modified time.Time `json:"modified"` // last modification time
}

//ts:export ArtifactList
type artifactList struct {
	Artifacts []ArtifactInfo `json:"artifacts"`
}

// ListArtifacts lists the servable web files under <workspace[0]>/artifacts/,
// newest first. Non-web files and generated/dependency directories are omitted.
func (h *Handler) ListArtifacts(w http.ResponseWriter, r *http.Request) {
	out := make([]ArtifactInfo, 0, 16)
	root := h.artifactsRoot(r.Context())
	if root != "" {
		ticket := h.artifactTickets.issue(root, time.Now())
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				//nolint:nilerr // an unreadable entry is skipped and the rest is listed
				return nil
			}
			if d.IsDir() {
				if p != root && (strings.HasPrefix(d.Name(), ".") || skipDirs[d.Name()]) {
					return filepath.SkipDir
				}
				return nil
			}
			if _, ok := artifactContentType(d.Name()); !ok {
				return nil
			}
			rel, rerr := filepath.Rel(root, p)
			if rerr != nil {
				//nolint:nilerr // an entry with no path under the root is skipped and the rest is listed
				return nil
			}
			rel = filepath.ToSlash(rel)
			var size int64
			var mod time.Time
			if info, ierr := d.Info(); ierr == nil {
				size = info.Size()
				mod = info.ModTime()
			}
			out = append(out, ArtifactInfo{
				Name:     d.Name(),
				Path:     rel,
				URL:      (&url.URL{Path: "/artifact/" + ticket + "/" + rel}).String(),
				Size:     size,
				Modified: mod,
			})
			return nil
		})
	}
	slices.SortFunc(out, func(a, b ArtifactInfo) int { return b.Modified.Compare(a.Modified) })
	httpjson.Write(w, http.StatusOK, artifactList{Artifacts: out})
}

// ServeArtifact serves one static artifact file from the folder that the ticket
// in the address was issued for. The request says nothing else about who asks:
// what a sandboxed page loads comes without a key and without a cookie. Access
// is confined to that directory via os.OpenRoot, so path traversal and
// symlinks that escape the root are rejected by the runtime; only whitelisted
// web content types are served, and responses are marked no-store so an
// artifact re-rendered in place is never served stale.
func (h *Handler) ServeArtifact(w http.ResponseWriter, r *http.Request) {
	base := h.artifactTickets.folder(r.PathValue("ticket"), time.Now())
	if base == "" {
		http.Error(w, "This address is not valid any more. Open the file again on the page Artifacts of the console.", http.StatusNotFound)
		return
	}
	rel := r.PathValue("path")
	if rel == "" {
		http.NotFound(w, r)
		return
	}
	ctype, ok := artifactContentType(rel)
	if !ok {
		http.NotFound(w, r)
		return
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer func() { _ = root.Close() }()

	f, err := root.Open(filepath.FromSlash(rel))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer func() { _ = f.Close() }()

	info, err := f.Stat()
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", artifactPolicy)
	// The address is the permission, so other websites do not get to see it.
	w.Header().Set("Referrer-Policy", "no-referrer")
	// A page without an origin asks for its fonts, modules and data as a
	// stranger. Whoever knows the ticket may read the file anyway.
	w.Header().Set("Access-Control-Allow-Origin", "*")
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}
