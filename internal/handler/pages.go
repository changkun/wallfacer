// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"latere.ai/x/wallfacer/internal/page"
	"latere.ai/x/wallfacer/internal/reply"
)

var (
	failPagesUnreadable = newFailure(http.StatusInternalServerError, "pages_unreadable",
		"The artifacts could not be read. See the server log.")
	failPageNotFound = newFailure(http.StatusNotFound, "page_not_found",
		"This artifact does not exist or was deleted.")
	failNoWebPage = newFailure(http.StatusBadRequest, "file_no_web_page",
		"This file is not a web page.")
	failPageNotDeleted = newFailure(http.StatusInternalServerError, "page_not_deleted",
		"The artifact could not be deleted. See the server log.")
)

// pagePolicy goes with every file of a page. The sandbox takes the origin of the
// console away from the page, in the frame as well as in a tab of its own, so
// its scripts can neither read an answer of the API nor the key in the page of
// the console, and the API refuses what they send. A window that the page opens
// is not bound by the sandbox, or a link to another website would open a broken
// one; a page in such a window brings this policy with it again.
const pagePolicy = "sandbox allow-scripts allow-forms allow-modals allow-downloads allow-popups allow-popups-to-escape-sandbox"

// pages returns the pages that Wallfacer keeps for the workspace, which the console calls artifacts.
func (b *Board) pages() page.Folder {
	return page.Of(filepath.Join(b.workspace.DataDir, b.key))
}

// pageFile is a web page or a picture that a browser can show.
//
//ts:export PageFile
type pageFile struct {
	Folder   string    `json:"folder"` // the one in which Wallfacer keeps pages, or one of the workspace
	Path     string    `json:"path"`   // from the folder on, with slashes
	Part     bool      `json:"part"`   // whether it belongs to a page and is none itself
	URL      string    `json:"url"`    // address to open, good for some hours: /page/<ticket>/<path>
	Size     int64     `json:"size"`   // bytes
	Modified time.Time `json:"modified"`
}

//ts:export PageList
type pageList struct {
	Pages []pageFile `json:"pages"`
}

// ListPages lists the pages that Wallfacer keeps for the workspace, the one that changed last
// first. Those of a repository are files like any other, see [Board.ExplorerPage].
func (b *Board) ListPages(w http.ResponseWriter, r *http.Request) {
	files, err := b.pages().List()
	if err != nil {
		fail(w, r, failPagesUnreadable, err)
		return
	}
	folder := b.pages().Dir()
	list := make([]pageFile, len(files))
	for i, file := range files {
		list[i] = pageFile{
			Folder: folder, Path: file.Path, Part: file.Part, URL: b.pageAddress(folder, file.Path),
			Size: file.Size, Modified: file.Modified,
		}
	}
	reply.JSON(w, http.StatusOK, pageList{Pages: list})
}

// pageAddress returns where a browser can show a file of a folder for some hours. The page there
// can read what else is in the folder and is of a kind that pages are made of.
func (h *Handler) pageAddress(folder, name string) string {
	return (&url.URL{Path: "/page/" + h.pageTickets.issue(folder, time.Now()) + "/" + name}).String()
}

// ExplorerPage tells where a browser can show the web page that a file of the workspace is. The
// address opens the folder of the file and no more of the repository: a page can come from
// anybody, and its scripts can send away what they read.
func (b *Board) ExplorerPage(w http.ResponseWriter, r *http.Request) {
	path, info, refused := b.findFile(r)
	if refused != nil {
		refused.answer(w, r)
		return
	}
	folder, name := filepath.Split(path.real)
	if !page.IsWebPage(name) {
		fail(w, r, failNoWebPage, nil)
		return
	}
	workspace := r.URL.Query().Get("workspace")
	within, err := filepath.Rel(workspace, path.named)
	if err != nil {
		fail(w, r, failFileOutside, err)
		return
	}
	reply.JSON(w, http.StatusOK, pageFile{
		Folder: workspace, Path: filepath.ToSlash(within), URL: b.pageAddress(filepath.Clean(folder), name),
		Size: info.Size(), Modified: info.ModTime(),
	})
}

// DeletePage deletes the page at ?path= for good, which is one that Wallfacer keeps.
func (b *Board) DeletePage(w http.ResponseWriter, r *http.Request) {
	switch err := b.pages().Delete(r.URL.Query().Get("path")); {
	case errors.Is(err, page.ErrNotFound):
		fail(w, r, failPageNotFound, nil)
	case err != nil:
		fail(w, r, failPageNotDeleted, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// ServePage serves one file of a page from the folder that the ticket
// in the address was issued for. The request says nothing else about who asks:
// what a sandboxed page loads comes without a key and without a cookie. Access
// is confined to that directory via os.OpenRoot, so path traversal and
// symlinks that escape the root are rejected by the runtime; only whitelisted
// web content types are served, and responses are marked no-store so a
// page re-rendered in place is never served stale.
func (h *Handler) ServePage(w http.ResponseWriter, r *http.Request) {
	base := h.pageTickets.folder(r.PathValue("ticket"), time.Now())
	if base == "" {
		http.Error(w, "This address is not valid any more. Open the page again in the console.", http.StatusNotFound)
		return
	}
	rel := r.PathValue("path")
	ctype := page.TypeOf(rel)
	if ctype == "" {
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
