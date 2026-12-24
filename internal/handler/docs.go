// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"io/fs"
	"net/http"
	"strings"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/logger"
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
	indexTitle string // for an index page without a heading
	sections   bool   // whether the headings of the reading order divide the list
}

var docTrees = []docTree{
	{category: "guide", index: "usage", indexTitle: "User Manual", sections: true},
	{category: "internals", index: "internals", indexTitle: "Technical Internals"},
}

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
	httpjson.Write(w, http.StatusOK, entries)
}

// list returns the pages of tree: its index, the ones the index lists, and then
// the rest by name.
func (d *Docs) list(tree docTree) []docEntry {
	dir := "docs/" + tree.category
	index, _ := fs.ReadFile(d.files, dir+"/"+tree.index+".md")
	order := readingOrder(string(index))

	entry := func(name, fallback string) docEntry {
		return docEntry{Slug: tree.category + "/" + name, Title: d.title(dir, name, fallback), Category: tree.category}
	}
	first := entry(tree.index, tree.indexTitle)
	if tree.sections && len(order) > 0 {
		first.Section = order[0].section
	}
	entries := []docEntry{first}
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
	slug := r.PathValue("slug")
	if strings.Contains(slug, "..") {
		http.Error(w, "invalid path", http.StatusBadRequest)
		return
	}
	data, err := fs.ReadFile(d.files, "docs/"+slug+".md")
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	if _, err := w.Write(data); err != nil {
		logger.Handler.Debug("docs content response write failed", "error", err)
	}
}

// ServeDocAsset serves a picture that a page refers to. The console turns the
// relative address in the page into /api/docs-asset/<category>/<path>.
func (d *Docs) ServeDocAsset(w http.ResponseWriter, r *http.Request) {
	path := r.PathValue("path")
	if strings.Contains(path, "..") {
		http.Error(w, "invalid path", http.StatusBadRequest)
		return
	}
	contentType := docAssetContentType(path)
	if contentType == "" {
		http.Error(w, "unsupported asset type", http.StatusBadRequest)
		return
	}
	data, err := fs.ReadFile(d.files, "docs/"+path)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "public, max-age=3600")
	if _, err := w.Write(data); err != nil {
		logger.Handler.Debug("docs asset response write failed", "error", err)
	}
}

// docAssetContentType maps a docs asset path to its image content type, or ""
// if the extension is not an embeddable doc image. The whitelist doubles as an
// access guard: only image files under docs/ are reachable via the asset route,
// never markdown or other embedded content.
func docAssetContentType(p string) string {
	switch {
	case strings.HasSuffix(p, ".png"):
		return "image/png"
	case strings.HasSuffix(p, ".jpg"), strings.HasSuffix(p, ".jpeg"):
		return "image/jpeg"
	case strings.HasSuffix(p, ".svg"):
		return "image/svg+xml"
	case strings.HasSuffix(p, ".webp"):
		return "image/webp"
	case strings.HasSuffix(p, ".gif"):
		return "image/gif"
	default:
		return ""
	}
}
