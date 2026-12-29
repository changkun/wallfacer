// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/reply"
)

var (
	failDocNotFound = newFailure(http.StatusNotFound, "doc_not_found",
		"This page was not found.")
	failDocAssetNotFound = newFailure(http.StatusNotFound, "doc_asset_not_found",
		"This picture was not found.")
)

// Docs serves the documentation that ships in the binary: the pages, their
// pictures and a search over them. It needs no workspace.
type Docs struct {
	files fs.FS
}

// NewDocs returns the documentation in files, which holds it under docs/.
func NewDocs(files fs.FS) *Docs {
	return &Docs{files: files}
}

// docTree is a directory of pages. Its index page lists the others under
// "## Reading Order", which is the one place that holds their order.
type docTree struct {
	category   string // the directory under docs/, which the slugs start with
	index      string
	indexTitle string // for one without a heading
	// sections is whether the headings of the reading order divide the list. An index with
	// sections has nothing but the list, and is none of its pages.
	sections bool
}

var docTrees = []docTree{
	{category: "guide", index: "usage", sections: true},
	{category: "internals", index: "internals", indexTitle: "Technical Internals"},
}

// docEntry is a page in the listing of the docs.
//
//ts:export DocEntry
type docEntry struct {
	Slug     string `json:"slug"`
	Title    string `json:"title"`
	Category string `json:"category"`
	Section  string `json:"section,omitempty"`
	Order    int    `json:"order"` // from 1; 0 for the index and for a page it does not list
}

// ListDocs lists the pages in reading order.
func (d *Docs) ListDocs(w http.ResponseWriter, _ *http.Request) {
	var entries []docEntry
	for _, tree := range docTrees {
		entries = append(entries, d.list(tree)...)
	}
	reply.JSON(w, http.StatusOK, entries)
}

// list returns the pages of tree: its index if that is a page of its own, the ones the index
// lists, and then the rest by name.
func (d *Docs) list(tree docTree) []docEntry {
	dir := "docs/" + tree.category
	index, _ := fs.ReadFile(d.files, dir+"/"+tree.index+".md")
	order := readingOrder(string(index))

	entry := func(name, fallback string) docEntry {
		return docEntry{Slug: tree.category + "/" + name, Title: d.title(dir, name, fallback), Category: tree.category}
	}
	var entries []docEntry
	if !tree.sections {
		entries = append(entries, entry(tree.index, tree.indexTitle))
	}
	listed := map[string]bool{tree.index: true}
	seq := 0
	for _, page := range order {
		listed[page.name] = true
		if _, err := fs.Stat(d.files, dir+"/"+page.name+".md"); err != nil {
			continue
		}
		seq++
		e := entry(page.name, page.name)
		e.Order = seq
		if tree.sections {
			e.Section = page.section
		}
		entries = append(entries, e)
	}
	for _, name := range d.pages(dir) {
		if !listed[name] {
			entries = append(entries, entry(name, name))
		}
	}
	return entries
}

// pages returns the names of the pages in dir without their extension.
func (d *Docs) pages(dir string) []string {
	files, _ := fs.ReadDir(d.files, dir)
	var names []string
	for _, f := range files {
		if name, ok := strings.CutSuffix(f.Name(), ".md"); ok && !f.IsDir() {
			names = append(names, name)
		}
	}
	return names
}

// title returns the title of the page called name in dir.
func (d *Docs) title(dir, name, fallback string) string {
	page, _ := fs.ReadFile(d.files, dir+"/"+name+".md")
	return docTitle(string(page), fallback)
}

// docTitle returns the first heading of a page, or fallback if it has none.
func docTitle(page, fallback string) string {
	for line := range strings.SplitSeq(page, "\n") {
		if title, ok := strings.CutPrefix(line, "# "); ok {
			return strings.TrimSpace(title)
		}
	}
	return fallback
}

type orderedPage struct {
	name    string
	section string // the "### " heading above it, or ""
}

// readingOrder returns the pages that the section "## Reading Order" of an
// index page links to, in order. Links to other directories are left out.
func readingOrder(index string) []orderedPage {
	var order []orderedPage
	inside, section := false, ""
	for line := range strings.SplitSeq(index, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "## ") {
			if inside {
				break
			}
			inside = line == "## Reading Order"
			continue
		}
		if !inside {
			continue
		}
		if heading, ok := strings.CutPrefix(line, "### "); ok {
			section = strings.TrimSpace(heading)
			continue
		}
		_, link, _ := strings.Cut(line, "](")
		target, _, _ := strings.Cut(link, ")")
		if name, ok := strings.CutSuffix(target, ".md"); ok && !strings.Contains(name, "/") {
			order = append(order, orderedPage{name: name, section: section})
		}
	}
	return order
}

// GetDoc serves the Markdown of one page.
func (d *Docs) GetDoc(w http.ResponseWriter, r *http.Request) {
	// An fs.FS refuses a path with "..", so nothing outside docs/ is read.
	page, err := fs.ReadFile(d.files, "docs/"+r.PathValue("slug")+".md")
	if err != nil {
		fail(w, r, failDocNotFound, err)
		return
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	if _, err := w.Write(page); err != nil {
		logger.Handler.Debug("docs content response write failed", "error", err)
	}
}

// ServeDocAsset serves a picture that a page refers to. The console turns the
// relative address in the page into /api/docs-asset/<category>/<path>.
func (d *Docs) ServeDocAsset(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("path")
	contentType, ok := pictureTypes[path.Ext(name)]
	if !ok {
		fail(w, r, failDocAssetNotFound, fmt.Errorf("%q does not end like a picture", name))
		return
	}
	picture, err := fs.ReadFile(d.files, "docs/"+name)
	if err != nil {
		fail(w, r, failDocAssetNotFound, err)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "public, max-age=3600")
	if _, err := w.Write(picture); err != nil {
		logger.Handler.Debug("docs asset response write failed", "error", err)
	}
}

// pictureTypes are the files that ServeDocAsset serves, by extension.
var pictureTypes = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".svg":  "image/svg+xml",
	".webp": "image/webp",
	".gif":  "image/gif",
}
