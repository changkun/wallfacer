// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"cmp"
	"context"
	"log/slog"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/mdlink"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// links keeps the links in texts right after files have moved: those that lead to a moved file,
// and those that stand in one. Paths are relative to a directory that has all of them.
type links struct {
	dir   string
	moved map[string]string // from the old path to the new one
}

// moving returns the change that also moves files of the place, by address. The links to them follow
// in the whole workspace folder.
func (p Place) moving(ctx context.Context, turns []turn, moved map[string]string) Change {
	c := Change{place: p, turns: turns, moved: moved}
	if len(moved) > 0 && !p.Outside() {
		c.beside = links{dir: p.Folder, moved: c.movedInGit()}.beside(ctx, p.InGit(Usual))
	}
	return c
}

// beside lists the Markdown files that are not among the specs and have a link to a moved file. What
// git ignores is left out: a folder of packages can have thousands of texts, and none is the
// person's. Without git nothing says what is, and only the specs follow.
func (l links) beside(ctx context.Context, specs string) []string {
	out, err := cmdexec.Git(l.dir, "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", ":(icase)*.md").
		WithContext(ctx).OutputBytes()
	if err != nil {
		slog.DebugContext(ctx, "spec: the texts beside the specs are not known", "folder", l.dir, "err", err)
		return nil
	}
	var files []string
	for file := range strings.SplitSeq(string(out), "\x00") {
		if file != "" && !strings.HasPrefix(file, specs+"/") && l.isIn(ctx, file) {
			files = append(files, file)
		}
	}
	return files
}

// isIn reports whether a file has a link to a moved one. A symbolic link has none: written, it would
// become a file of its own. Neither has one that git knows and the person has deleted.
func (l links) isIn(ctx context.Context, file string) bool {
	abs := filepath.Join(l.dir, filepath.FromSlash(file))
	if info, err := os.Lstat(abs); err != nil || !info.Mode().IsRegular() {
		return false
	}
	text, err := wholefile.Read(abs)
	if err != nil {
		slog.WarnContext(ctx, "spec: links in a file are not looked at", "file", abs, "err", err)
		return false
	}
	return l.in(string(text), file) != string(text)
}

// in returns the text of a file, which was at a path, with its links as they have to be now.
func (l links) in(text, file string) string {
	was, now := path.Dir(file), path.Dir(cmp.Or(l.moved[file], file))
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

// isThere reports whether a path exists. What is outside of the directory is taken to exist: it
// can be on another computer and not on this one.
func (l links) isThere(target string) bool {
	if target == ".." || strings.HasPrefix(target, "../") {
		return true
	}
	_, err := os.Stat(filepath.Join(l.dir, filepath.FromSlash(target)))
	return err == nil
}
