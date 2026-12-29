// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/mdlink"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// relink keeps the links in the Markdown files below specs/ right after files of the folder
// have moved: those that lead to a moved file, and those that stand in one. It returns the
// files that it wrote, and writes none when it fails.
func relink(folder string, moved map[string]string) ([]string, error) {
	l := links{folder: folder, moved: moved, before: inverse(moved)}
	var files, paths, texts []string
	err := filepath.WalkDir(filepath.Join(folder, "specs"), func(abs string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		file := File{Folder: folder, Abs: abs}.rel()
		if !d.Type().IsRegular() || !Is(file) {
			return nil // a symbolic link would become a file of its own
		}
		text, err := wholefile.Read(abs)
		if err != nil {
			return err
		}
		if next := l.in(string(text), file); next != string(text) {
			files, paths, texts = append(files, file), append(paths, abs), append(texts, next)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("look for links to what has moved: %w", err)
	}
	_, err = changeAll(paths, func(i int, perm os.FileMode) error {
		return wholefile.Write(paths[i], []byte(texts[i]), perm)
	})
	return files, err
}

// links knows where files of a folder have gone. Paths are relative to the folder.
type links struct {
	folder string
	moved  map[string]string // from the old path to the new one
	before map[string]string // from the new path to the old one
}

// in returns the text of a file, which can be one that has moved, with its links as they have to
// be now.
func (l links) in(text, file string) string {
	was, now := path.Dir(file), path.Dir(file)
	if old, ok := l.before[file]; ok {
		was = path.Dir(old)
	}
	return mdlink.Rewrite(text, func(destination string) string {
		return l.destination(destination, was, now)
	})
}

// schemeRe begins an address, which is no path.
var schemeRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)

// destination returns the destination of a link in a file that was in one directory and is in
// another, which can be the same.
//
// A link that led nowhere stays as it is. It may be one that was written before the file went to
// the archive, by a Wallfacer that did not change links, and be right again when it is back.
func (l links) destination(destination, was, now string) string {
	file, rest := destination, ""
	if i := strings.IndexAny(destination, "?#"); i >= 0 {
		file, rest = destination[:i], destination[i:]
	}
	if file == "" || file[0] == '/' || schemeRe.MatchString(file) {
		return destination
	}
	name, err := url.PathUnescape(file)
	if err != nil {
		return destination
	}
	target := path.Join(was, name)
	to, hasMoved := l.moved[target]
	if !hasMoved {
		to = target
	}
	if path.Join(now, name) == to || !hasMoved && !l.isThere(target) {
		return destination
	}
	rel, err := filepath.Rel(filepath.FromSlash(now), filepath.FromSlash(to))
	if err != nil {
		return destination
	}
	written := inLink.Replace(filepath.ToSlash(rel))
	if strings.HasSuffix(file, "/") {
		written += "/"
	}
	return written + rest
}

// inLink writes the characters of a path that end or change the destination of a link.
var inLink = strings.NewReplacer("%", "%25", " ", "%20", "(", "%28", ")", "%29", "<", "%3C", ">", "%3E", "?", "%3F", "#", "%23", `\`, "%5C")

// isThere reports whether a path of the folder exists. What is outside the folder is taken to
// exist: it can be on another computer and not on this one.
func (l links) isThere(target string) bool {
	if target == ".." || strings.HasPrefix(target, "../") {
		return true
	}
	_, err := os.Stat(filepath.Join(l.folder, filepath.FromSlash(target)))
	return err == nil
}
