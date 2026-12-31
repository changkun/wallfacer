// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package page knows the pages of a workspace: web pages and pictures that are made for a
// person to look at. Those that are no part of a project are kept by Wallfacer, in the data
// of the workspace, so that they work with every repository and leave nothing in it. The
// console calls them artifacts.
package page

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/folderlist"
)

// ErrNotFound is the answer for a page that is not there.
var ErrNotFound = errors.New("there is no such page")

// types are the files that a page can be made of. Anything else, such as source code, an
// archive or a program, is not served: a page reads what is beside it, which in a repository is
// more than the page, and no browser has to guess what it gets.
var types = map[string]string{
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

// TypeOf returns the content type of a file by its path, with slashes, and "" for one that is not
// served. Nothing hidden is: it has the settings of programs, and some hold a password.
func TypeOf(name string) string {
	if slices.ContainsFunc(strings.Split(name, "/"), func(part string) bool { return strings.HasPrefix(part, ".") }) {
		return ""
	}
	return types[strings.ToLower(path.Ext(name))]
}

// IsWebPage reports whether a file is one that a browser shows as a page, by its name.
func IsWebPage(name string) bool { return strings.HasPrefix(TypeOf(name), "text/html") }

func isPicture(name string) bool { return strings.HasPrefix(TypeOf(name), "image/") }

// isFront reports whether a page is the one that a folder begins with.
func isFront(name string) bool {
	return IsWebPage(name) && strings.EqualFold(strings.TrimSuffix(path.Base(name), path.Ext(name)), "index")
}

// A Folder has pages, and the files that they are made of.
type Folder struct{ dir string }

// Of returns the pages that Wallfacer keeps for the workspace whose data are in the folder
// data.
func Of(data string) Folder { return Folder{filepath.Join(data, "pages")} }

// Dir is where the pages are, as a whole path: an agent works in another folder than this
// program. The folder need not exist.
func (f Folder) Dir() string {
	dir, err := filepath.Abs(f.dir)
	if err != nil {
		logger.Store.Warn("the folder of the pages has no whole path", "folder", f.dir, "error", err)
		return f.dir
	}
	return dir
}

// Make makes the folder. A program with a sandbox lets its agent write only into one that is
// there.
func (f Folder) Make() error {
	if err := os.MkdirAll(f.dir, 0o755); err != nil {
		return fmt.Errorf("make the folder of the pages: %w", err)
	}
	return nil
}

// Tell says to an agent where it writes what the person wants to look at. Every agent of a
// workspace gets the same text, and gets it nowhere else.
func (f Folder) Tell() string {
	return fmt.Sprintf("When the person asks for an artifact, which is something to look at that is no part of the project, such as slides, a report or a chart, "+
		"write it into the folder %s and not into the repository: one HTML file with everything in it, and with a name that tells people what it is, such as `Release plan.html`. "+
		"Write this name between backticks in your answer, without the folder: a press on it opens the file.", f.Dir())
}

// File is a web page or a picture.
type File struct {
	Path     string // in the folder, with slashes
	Size     int64
	Modified time.Time
	// Part is set for one that belongs to a page and is none itself: what is in a folder with
	// an index.html, and a picture in a folder with a web page.
	Part bool
}

// List returns the web pages and the pictures, the one that changed last first. What is hidden
// and packages that were installed are left out.
func (f Folder) List() ([]File, error) {
	files := []File{}
	there, err := folderlist.IsThere(f.dir)
	if err != nil {
		return nil, fmt.Errorf("list the pages: %w", err)
	}
	if !there {
		return files, nil
	}
	err = fs.WalkDir(os.DirFS(f.dir), ".", func(at string, d fs.DirEntry, err error) error {
		switch {
		case err != nil && at == ".":
			return err
		case err != nil:
			return nil //nolint:nilerr // the others are there all the same
		case d.IsDir():
			if at != "." && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		case !IsWebPage(d.Name()) && !isPicture(d.Name()):
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil //nolint:nilerr // it was deleted since the folder was read
		}
		files = append(files, File{Path: at, Size: info.Size(), Modified: info.ModTime()})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list the pages: %w", err)
	}
	markParts(files)
	slices.SortFunc(files, func(a, b File) int { return cmp.Or(b.Modified.Compare(a.Modified), cmp.Compare(a.Path, b.Path)) })
	return files, nil
}

func markParts(files []File) {
	hasPage, hasFront := map[string]bool{}, map[string]bool{}
	for _, file := range files {
		in := path.Dir(file.Path)
		hasPage[in] = hasPage[in] || IsWebPage(file.Path)
		hasFront[in] = hasFront[in] || isFront(file.Path)
	}
	for i := range files {
		// What is beside other pages at the top belongs to nothing.
		for in := path.Dir(files[i].Path); in != "."; in = path.Dir(in) {
			isItself := isFront(files[i].Path) && in == path.Dir(files[i].Path)
			if hasFront[in] && !isItself || hasPage[in] && isPicture(files[i].Path) {
				files[i].Part = true
			}
		}
	}
}

// Delete removes a page for good. One that begins its folder goes with all that is in there.
func (f Folder) Delete(name string) error {
	files, err := f.List()
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(files, func(file File) bool { return file.Path == name && !file.Part }) {
		return ErrNotFound
	}
	if in := path.Dir(name); isFront(name) && in != "." {
		name = in
	}
	if err := os.RemoveAll(filepath.Join(f.dir, filepath.FromSlash(name))); err != nil {
		return fmt.Errorf("delete the page: %w", err)
	}
	return nil
}
