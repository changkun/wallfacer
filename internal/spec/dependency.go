// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// A MissingDependencyError is returned for a spec that names something in depends_on that does
// not exist, so that nobody can say whether it is done.
type MissingDependencyError struct {
	Path  string
	Names []string // as they are in the header
}

func (e *MissingDependencyError) Error() string {
	return e.Path + ": depends on " + strings.Join(e.Names, ", ") + ", which does not exist"
}

// meantBy returns the addresses that the spec at of can mean by a name in depends_on: the
// path from the folder, or else the one beside the spec. One that leads out of the folder is none.
func meantBy(of, named string) []string {
	named = filepath.ToSlash(named)
	if path.IsAbs(named) || named == "" {
		return nil
	}
	paths := []string{path.Clean(named), path.Join(path.Dir(of), named)}
	paths = slices.DeleteFunc(paths, func(p string) bool { return p == ".." || strings.HasPrefix(p, "../") })
	for i, p := range paths {
		paths[i] = LogicalPath(p)
	}
	return paths
}

// dependency finds what the spec names in depends_on: in its own place, or else in one of the
// others. A file that is no spec of any of them is found too, without a place.
func (f File) dependency(others []Place, named string) (File, bool) {
	for _, p := range meantBy(f.Path, named) {
		if dep, found := Find([]Place{f.Place}, p); found {
			return dep, true
		}
	}
	if whole := path.Clean(filepath.ToSlash(named)); !path.IsAbs(whole) {
		if dep, found := Find(others, LogicalPath(whole)); found {
			return dep, true
		}
	}
	return f.outside(others, named)
}

// outside finds a dependency that is named by the path of its file, or by its address and a path
// to the folder that has it.
func (f File) outside(others []Place, named string) (File, bool) {
	at := []string{named}
	if !filepath.IsAbs(named) {
		at = []string{filepath.Join(f.Folder, named), filepath.Join(filepath.Dir(f.Abs), named)}
	}
	for _, abs := range at {
		for _, place := range others {
			address := place.Address(abs)
			if rel, within := below(place.Folder, abs); within && filepath.IsAbs(address) {
				address = rel
			}
			if dep, found := Find([]Place{place}, LogicalPath(address)); found {
				return dep, true
			}
		}
		if info, err := f.stat(abs); err == nil && !info.IsDir() {
			return File{Path: named, Abs: abs}, true
		}
	}
	return File{}, false
}

// stat describes what is at a whole path, which can be outside of the folder of the place.
func (p Place) stat(abs string) (fs.FileInfo, error) {
	return p.Code.Files(filepath.Dir(abs)).Stat(filepath.Base(abs))
}

// checkDependencies returns a [MissingDependencyError] when the spec names something in
// depends_on that is not there. others are the places of the workspace.
func (f File) checkDependencies(others []Place, s *Spec) error {
	var missing []string
	for _, named := range s.DependsOn {
		if _, found := f.dependency(others, named); !found {
			missing = append(missing, named)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return &MissingDependencyError{f.Path, missing}
}

// nameDependencies has every spec of the tree name what it depends on by the key that this has in
// the tree. What is not in the tree keeps its name.
func (t *Tree) nameDependencies() {
	for key, node := range t.All {
		for i, named := range node.Value.DependsOn {
			for _, p := range meantBy(key, named) {
				if _, found := t.All[p]; found {
					node.Value.DependsOn[i] = p
					break
				}
			}
		}
	}
}
