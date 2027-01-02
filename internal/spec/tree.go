// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/place"
)

// FileError is a spec file that is left out of the tree because it cannot be
// used. Every other error in Tree.Errs is a directory that could not be read.
type FileError struct {
	Path string // where the file is, as "specs/..." with forward slashes
	Err  error
}

func (e *FileError) Error() string { return e.Path + ": " + e.Err.Error() }

func (e *FileError) Unwrap() error { return e.Err }

// build walks the directory of the place and assembles the spec tree.
// Parse errors are collected in Tree.Errs rather than aborting the build.
//
// Specs are freeform: a spec may live as a loose .md file directly under
// specs/ (no track) or inside a (possibly nested) track folder. Both appear
// in the tree; the only top-level file excluded is README.md (the index).
func (p Place) build() (*Tree, error) {
	tree := newTree()

	entries, err := p.held().Entries(p.InGit(Usual))
	if err != nil {
		return nil, fmt.Errorf("read specs dir: %w", err)
	}
	if len(entries) == 0 {
		return tree, nil
	}

	// Scan specs/ as a single directory: scanDir handles loose .md files,
	// matching child folders, and orphan track folders uniformly. The
	// .archive/ subtree is skipped here and scanned separately so its specs
	// surface at their logical (un-archived) paths.
	tree.Errs = append(tree.Errs, p.scanDir(tree, Usual, nil)...)

	// Second pass: relocated archived specs under specs/.archive/. They are
	// keyed by their logical path (the .archive/ segment stripped) so every
	// reference and the UI keep working; their status is forced archived.
	if info, err := p.held().Stat(p.InGit(archivePrefix)); err == nil && info.IsDir() {
		tree.Errs = append(tree.Errs, p.scanArchiveDir(tree)...)
	}
	tree.nameDependencies()

	return tree, nil
}

// scanArchiveDir walks specs/.archive/ and adds each archived spec to the tree
// at its logical path (physical .archive/ location stripped), forcing archived
// status and recording the physical path. Specs are added parent-before-child
// (sorted by logical path) so an archived child attaches to its parent —
// which may itself be live (already in the tree) or archived.
func (p Place) scanArchiveDir(tree *Tree) []error {
	var errs []error
	type archEntry struct{ at, logical string }
	var entries []archEntry
	walkErr := place.Walk(p.held(), p.InGit(archivePrefix), func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(file, ".md") || d.Name() == "README.md" {
			return nil
		}
		at := p.addressInGit(file)
		entries = append(entries, archEntry{at, LogicalPath(at)})
		return nil
	})
	if walkErr != nil {
		errs = append(errs, fmt.Errorf("scan archive dir %s: %w", p.File(archivePrefix), walkErr))
	}
	slices.SortFunc(entries, func(a, b archEntry) int { return strings.Compare(a.logical, b.logical) })

	for _, e := range entries {
		if _, exists := tree.All[e.logical]; exists {
			errs = append(errs, &FileError{Path: e.at, Err: fmt.Errorf("a live spec exists at %s", e.logical)})
			continue
		}
		s, parseErr := p.Parse(e.at)
		if parseErr != nil {
			if errors.Is(parseErr, ErrMissingFrontmatter) {
				s = p.docNode(e.at)
			} else {
				errs = append(errs, &FileError{Path: e.at, Err: parseErr})
				continue
			}
		}
		s.Path = e.logical
		s.Track = Track(e.logical)
		if !s.Doc {
			s.Status = StatusArchived // physical location is authoritative
		}

		if parentKey := archiveLogicalParent(e.logical); parentKey != "" {
			if _, ok := tree.All[parentKey]; ok {
				tree.Add(e.logical, s, &parentKey)
				continue
			}
		}
		tree.Add(e.logical, s, nil)
	}
	return errs
}

// archiveLogicalParent returns the logical parent key for a logical spec path,
// or "" when the spec sits at the track root. specs/a/b/c.md -> specs/a/b.md.
func archiveLogicalParent(logical string) string {
	dir := path.Dir(logical)
	if dir == "specs" || dir == "." || dir == "/" {
		return ""
	}
	return dir + ".md"
}

// docNode synthesizes a render-only node for a frontmatter-less markdown file.
// It has no status and no lifecycle; the title is the file's first `# H1`,
// falling back to a title-cased filename. Slices are non-nil to match the
// shape ParseBytes guarantees for real specs.
func (p Place) docNode(at string) *Spec {
	title, _ := p.firstH1At(at, TitleFromFilename(at))
	return &Spec{
		Title:     title,
		Doc:       true,
		DependsOn: []string{},
		Affects:   []string{},
	}
}

// scanDir scans the directory at an address for .md spec files, recursing into
// matching subdirectories for child specs.
func (p Place) scanDir(tree *Tree, dir string, parentKey *string) []error {
	entries, err := p.held().ReadDir(p.InGit(dir))
	if err != nil {
		return []error{fmt.Errorf("read dir %s: %w", p.File(dir), err)}
	}

	var errs []error

	// First pass: collect .md files.
	mdFiles := map[string]string{} // base name (without .md) -> address
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		if e.Name() == "README.md" {
			continue // index/readme, not a spec
		}
		base := strings.TrimSuffix(e.Name(), ".md")
		mdFiles[base] = path.Join(dir, e.Name())
	}

	// Sort bases for deterministic tree order across calls.
	bases := make([]string, 0, len(mdFiles))
	for base := range mdFiles {
		bases = append(bases, base)
	}
	slices.Sort(bases)

	// Second pass: build nodes from .md files and check for child directories.
	for _, base := range bases {
		relPath := mdFiles[base]

		s, parseErr := p.Parse(relPath)
		if parseErr != nil {
			// A frontmatter-less file is not an error: surface it as a
			// render-only doc node instead of dropping it silently. Genuine
			// parse failures (malformed YAML) still go to tree.Errs.
			if errors.Is(parseErr, ErrMissingFrontmatter) {
				s = p.docNode(relPath)
			} else {
				errs = append(errs, &FileError{Path: relPath, Err: parseErr})
				continue
			}
		}
		s.Path = relPath
		s.Track = Track(relPath)

		tree.Add(relPath, s, parentKey)

		// Check for matching subdirectory.
		childDir := path.Join(dir, base)
		if info, statErr := p.held().Stat(p.InGit(childDir)); statErr == nil && info.IsDir() {
			childErrs := p.scanDir(tree, childDir, &relPath)
			errs = append(errs, childErrs...)

			// Reorder children based on the order they appear as
			// markdown links in the parent spec's body.
			reorderChildren(tree, relPath, s.Body)
		}
	}

	// Third pass: find orphan directories (no matching .md file) and still
	// scan their children.
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if e.Name() == archiveSegment {
			continue // relocated archived specs are scanned separately
		}
		if _, hasMD := mdFiles[e.Name()]; hasMD {
			continue
		}
		childDir := path.Join(dir, e.Name())
		childErrs := p.scanDir(tree, childDir, parentKey)
		errs = append(errs, childErrs...)
	}

	return errs
}

// mdLinkRe matches markdown links with .md targets: [text](path.md)
var mdLinkRe = regexp.MustCompile(`\[[^\]]*\]\(([^)]+\.md)\)`)

// reorderChildren reorders a parent node's children to match the order
// child specs appear as markdown links in the parent's body. Children
// not referenced in the body keep their existing (alphabetical) order
// and are appended after the referenced ones.
func reorderChildren(tree *Tree, parentKey, body string) {
	parent, ok := tree.All[parentKey]
	if !ok || len(parent.Children) <= 1 {
		return
	}

	matches := mdLinkRe.FindAllStringSubmatch(body, -1)
	if len(matches) == 0 {
		return
	}

	// Resolve link targets relative to the parent spec's directory
	// to obtain tree keys.
	parentDir := filepath.Dir(parentKey)
	childByKey := make(map[string]*Node, len(parent.Children))
	for _, child := range parent.Children {
		childByKey[child.Key] = child
	}

	seen := make(map[string]bool)
	ordered := make([]*Node, 0, len(parent.Children))
	for _, m := range matches {
		resolved := filepath.ToSlash(filepath.Join(parentDir, m[1]))
		if child, ok := childByKey[resolved]; ok && !seen[resolved] {
			ordered = append(ordered, child)
			seen[resolved] = true
		}
	}

	// Append unreferenced children in their original order.
	for _, child := range parent.Children {
		if !seen[child.Key] {
			ordered = append(ordered, child)
		}
	}

	parent.Children = ordered
}
