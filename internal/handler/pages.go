// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/reply"
)

// pageContentTypes whitelists the web content types Wallfacer serves from a
// workspace pages directory. Anything outside this set (source files,
// archives, binaries) is treated as not-found, so the directory cannot be used
// to read arbitrary repository files and no response is ever MIME-sniffed.
var pageContentTypes = map[string]string{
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

// pageContentType returns the whitelisted content type for a file name and
// whether the extension is servable at all.
func pageContentType(name string) (string, bool) {
	ct, ok := pageContentTypes[strings.ToLower(filepath.Ext(name))]
	return ct, ok
}

// pagePolicy goes with every page. The sandbox takes the origin of the
// console away from the page, in the frame as well as in a tab of its own, so
// its scripts can neither read an answer of the API nor the key in the page of
// the console, and the API refuses what they send. A window that the page opens
// is not bound by the sandbox, or a link to another website would open a broken
// one; a page in such a window brings this policy with it again.
const pagePolicy = "sandbox allow-scripts allow-forms allow-modals allow-downloads allow-popups allow-popups-to-escape-sandbox"

// pagesRoot resolves the pages directory for the workspace.
// Pages are served from the first configured workspace folder only, which
// is where chat and spec agents write (their CWD is workspaces[0]); this keeps
// a path unambiguous even when a multi-folder workspace holds the same file
// name twice. Returns "" for a workspace without a folder.
func (b *Board) pagesRoot() string {
	ws := b.Folders()
	if len(ws) == 0 {
		return ""
	}
	return filepath.Join(ws[0], "artifacts")
}

// PageFile describes one static page for the gallery listing.
//
//ts:export PageFile
type PageFile struct {
	Name     string    `json:"name"`     // base file name
	Path     string    `json:"path"`     // slash path relative to the pages dir
	URL      string    `json:"url"`      // address to open, good for some hours: /page/<ticket>/<path>
	Size     int64     `json:"size"`     // bytes
	Modified time.Time `json:"modified"` // last modification time
}

//ts:export PageList
type pageList struct {
	Pages []PageFile `json:"pages"`
}

// ListPages lists the servable web files under <workspace[0]>/artifacts/,
// newest first. Non-web files and generated/dependency directories are omitted.
func (b *Board) ListPages(w http.ResponseWriter, _ *http.Request) {
	out := make([]PageFile, 0, 16)
	root := b.pagesRoot()
	if root != "" {
		ticket := b.pageTickets.issue(root, time.Now())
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
			if _, ok := pageContentType(d.Name()); !ok {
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
			out = append(out, PageFile{
				Name:     d.Name(),
				Path:     rel,
				URL:      (&url.URL{Path: "/page/" + ticket + "/" + rel}).String(),
				Size:     size,
				Modified: mod,
			})
			return nil
		})
	}
	slices.SortFunc(out, func(a, b PageFile) int { return b.Modified.Compare(a.Modified) })
	reply.JSON(w, http.StatusOK, pageList{Pages: out})
}

// ServePage serves one static page file from the folder that the ticket
// in the address was issued for. The request says nothing else about who asks:
// what a sandboxed page loads comes without a key and without a cookie. Access
// is confined to that directory via os.OpenRoot, so path traversal and
// symlinks that escape the root are rejected by the runtime; only whitelisted
// web content types are served, and responses are marked no-store so an
// page re-rendered in place is never served stale.
func (h *Handler) ServePage(w http.ResponseWriter, r *http.Request) {
	base := h.pageTickets.folder(r.PathValue("ticket"), time.Now())
	if base == "" {
		http.Error(w, "This address is not valid any more. Open the page again from Files in the console.", http.StatusNotFound)
		return
	}
	rel := r.PathValue("path")
	if rel == "" {
		http.NotFound(w, r)
		return
	}
	ctype, ok := pageContentType(rel)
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
	w.Header().Set("Content-Security-Policy", pagePolicy)
	// The address is the permission, so other websites do not get to see it.
	w.Header().Set("Referrer-Policy", "no-referrer")
	// A page without an origin asks for its fonts, modules and data as a
	// stranger. Whoever knows the ticket may read the file anyway.
	w.Header().Set("Access-Control-Allow-Origin", "*")
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}
