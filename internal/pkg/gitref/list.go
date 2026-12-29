// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitref

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
)

// A Ref is one of a repository.
type Ref struct {
	Name   string
	Object string // which is a tag and no commit, for a tag with a text
	SameAs string // the ref that it is only another name of, or ""
}

// Below returns the refs whose names are one of some names with a slash and more after it, sorted
// by name. One that is only another name of a ref that is not there is left out, as git does.
func Below(ctx context.Context, dir string, names ...string) ([]Ref, error) {
	folders := make([]string, len(names))
	for i, name := range names {
		folders[i] = strings.TrimSuffix(name, "/") + "/"
	}
	if repo, ok := gitfolder.Beside(dir); ok {
		if all, ok := listed(repo, folders); ok {
			return all, nil
		}
	} else if gitfolder.InNone(dir) {
		return nil, fmt.Errorf("%s: %w", dir, gitfolder.ErrNone)
	}
	out, err := cmdexec.Git(dir, append([]string{"for-each-ref", "--format=%(refname) %(objectname) %(symref)"}, folders...)...).WithContext(ctx).Output()
	if err != nil {
		return nil, fmt.Errorf("list the refs of %s: %w", dir, err)
	}
	var all []Ref
	for line := range strings.Lines(out) {
		fields := append(strings.Fields(line), "")
		all = append(all, Ref{Name: fields[0], Object: fields[1], SameAs: fields[2]})
	}
	return all, nil
}

// listed is Below, unless only git can tell.
func listed(repo gitfolder.Place, folders []string) ([]Ref, bool) {
	if !hasFiles(repo) {
		return nil, false
	}
	found := map[string]Ref{}
	for _, folder := range folders {
		if !addFiles(repo, folder, found) {
			return nil, false
		}
	}
	// Last, because git packs a ref before it removes the file.
	if !addPacked(repo, folders, found) {
		return nil, false
	}
	maps.DeleteFunc(found, func(_ string, r Ref) bool { return r.Object == "" })
	return slices.SortedFunc(maps.Values(found), func(a, b Ref) int { return strings.Compare(a.Name, b.Name) }), true
}

// hasFiles reports whether a repository keeps its refs in files. One that does not has no folder
// for its branches.
func hasFiles(repo gitfolder.Place) bool {
	info, err := os.Stat(filepath.Join(repo.Common, "refs", "heads"))
	return err == nil && info.IsDir()
}

// addFiles adds the refs that have a file in a folder. It is false for one that git would have to
// judge.
func addFiles(repo gitfolder.Place, folder string, found map[string]Ref) bool {
	top := filepath.Join(repo.Common, filepath.FromSlash(folder))
	err := filepath.WalkDir(top, func(path string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) { // nothing has such a name, or it was packed just now
			return nil
		}
		if err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 { // which can be another name, or a folder that is elsewhere
			return errOnlyGit
		}
		if name := d.Name(); path != top && (strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".lock")) { // which no ref is called
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() || path == top {
			return nil
		}
		in, err := filepath.Rel(top, path)
		if err != nil {
			return err
		}
		ref, ok := inFile(repo, folder+filepath.ToSlash(in), path)
		if !ok {
			return errOnlyGit
		}
		if ref.Name != "" {
			found[ref.Name] = ref
		}
		return nil
	})
	return err == nil
}

var errOnlyGit = errors.New("only git can tell")

// inFile reads the file of a ref. The ref is empty when the file has gone, and has no object when it
// is another name of one that is not there: a line in the list of packed refs counts for neither.
func inFile(repo gitfolder.Place, name, path string) (Ref, bool) {
	if !canBeName(name) {
		return Ref{}, false
	}
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Ref{}, true
	}
	at := strings.TrimSpace(string(content))
	if err == nil && IsHash(at) {
		return Ref{Name: name, Object: at}, true
	}
	if err != nil || !strings.HasPrefix(at, "ref:") {
		return Ref{}, false
	}
	leads, ok := read(repo, name)
	return Ref{Name: name, Object: leads.commit, SameAs: leads.name}, ok
}

// canBeName reports whether git takes a name for that of a ref. Another program can have put a file
// among the refs, such as a copy of one, which git passes over with a warning.
func canBeName(name string) bool {
	return !strings.ContainsAny(name, " ~^:?*[\\\x7f") && !strings.Contains(name, "..") && !strings.Contains(name, "@{") &&
		!strings.HasSuffix(name, ".") && !strings.ContainsFunc(name, func(r rune) bool { return r < ' ' })
}

// addPacked adds the refs of the list of packed ones that have no file.
func addPacked(repo gitfolder.Place, folders []string, found map[string]Ref) bool {
	list, err := os.ReadFile(filepath.Join(repo.Common, "packed-refs"))
	if err != nil {
		return errors.Is(err, fs.ErrNotExist)
	}
	for line := range strings.Lines(string(list)) {
		if strings.HasPrefix(line, "#") || strings.HasPrefix(line, "^") { // what the tag above it is of
			continue
		}
		object, name, _ := strings.Cut(strings.TrimRight(line, "\r\n"), " ")
		if !IsHash(object) || name == "" {
			return false
		}
		if _, there := found[name]; there || !slices.ContainsFunc(folders, func(folder string) bool { return strings.HasPrefix(name, folder) }) {
			continue
		}
		found[name] = Ref{Name: name, Object: object}
	}
	return true
}
