// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package yamldir stores definitions that a user writes, one YAML file each, in
// one directory. The user edits the files by hand as well as through the
// server, so a file can be broken at any time. It is a problem of that file
// alone: the other definitions load, and can be written and removed.
package yamldir

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// ErrFileTaken is returned by [Kind.Write] when the file a new definition would
// get holds something else, such as a definition that is broken.
var ErrFileTaken = errors.New("the file for this definition holds something else")

// Kind is one kind of definition, identified by a slug.
type Kind[T any] struct {
	Label string // names the kind in errors, such as "agents"
	// Parse reads one file and checks everything about it that does not depend
	// on other files. It returns the slug with the definition.
	Parse func(body []byte) (slug string, definition T, err error)
	// Reserved reports a slug that a file may not define.
	Reserved func(slug string) bool
}

// Problem says why a file defines nothing.
type Problem struct {
	Path string
	Err  error
}

type entry[T any] struct {
	path, slug string
	definition T
}

// Load returns the definitions of the .yaml and .yml files in dir in the order
// of their names, and the files that define nothing. Of two files with the same
// slug the first counts. A directory that does not exist, or an empty dir, has
// no definitions. The error is about the directory, never about one file.
func (k Kind[T]) Load(dir string) ([]T, []Problem, error) {
	entries, problems, err := k.load(dir)
	if err != nil {
		return nil, nil, err
	}
	definitions := make([]T, len(entries))
	for i, e := range entries {
		definitions[i] = e.definition
	}
	return definitions, problems, nil
}

func (k Kind[T]) load(dir string) ([]entry[T], []Problem, error) {
	paths, err := k.files(dir)
	if err != nil {
		return nil, nil, err
	}
	var entries []entry[T]
	var problems []Problem
	definedIn := map[string]string{}
	for _, path := range paths {
		e, err := k.read(path)
		if err == nil && definedIn[e.slug] != "" {
			err = fmt.Errorf("the slug %q is already defined in %s", e.slug, filepath.Base(definedIn[e.slug]))
		}
		if err != nil {
			problems = append(problems, Problem{Path: path, Err: err})
			continue
		}
		definedIn[e.slug] = path
		entries = append(entries, e)
	}
	return entries, problems, nil
}

func (k Kind[T]) files(dir string) ([]string, error) {
	if dir == "" {
		return nil, nil
	}
	items, err := os.ReadDir(dir)
	if err != nil {
		// Windows reports a file in the directory's place as a path that does
		// not exist, so a missing path counts only when nothing is there.
		if _, statErr := os.Lstat(dir); os.IsNotExist(err) && os.IsNotExist(statErr) {
			return nil, nil
		}
		return nil, fmt.Errorf("read %s dir %s: %w", k.Label, dir, err)
	}
	var paths []string
	for _, item := range items {
		ext := strings.ToLower(filepath.Ext(item.Name()))
		if !item.IsDir() && (ext == ".yaml" || ext == ".yml") {
			paths = append(paths, filepath.Join(dir, item.Name()))
		}
	}
	return paths, nil
}

func (k Kind[T]) read(path string) (entry[T], error) {
	body, err := wholefile.Read(path)
	if err != nil {
		return entry[T]{}, err
	}
	return k.parse(path, body)
}

func (k Kind[T]) parse(path string, body []byte) (entry[T], error) {
	slug, definition, err := k.Parse(body)
	switch {
	case err != nil:
	case slug == "":
		err = errors.New("slug is required")
	case !sanitize.IsSlug(slug):
		err = fmt.Errorf("slug %q is not kebab-case (2-40 chars, lowercase, digits, hyphens)", slug)
	case k.Reserved(slug):
		err = fmt.Errorf("the slug %q is built in; use another one", slug)
	}
	return entry[T]{path: path, slug: slug, definition: definition}, err
}

// Write stores body as the definition of slug: in the file that defines it, or
// in a new file <slug>.yaml. A body that Load would not accept is refused and
// changes nothing.
func (k Kind[T]) Write(dir, slug string, body []byte) error {
	written, err := k.parse("", body)
	if err != nil {
		return err
	}
	if written.slug != slug {
		return fmt.Errorf("the definition is of %q, want %q", written.slug, slug)
	}
	path, defined, err := k.find(dir, slug)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(path); err == nil && !defined {
		return fmt.Errorf("%w: %s", ErrFileTaken, path)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", dir, err)
	}
	if err := wholefile.Write(path, body, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// Remove deletes the file that defines slug. When none does it deletes a broken
// <slug>.yaml. It is no error when there is nothing to delete.
func (k Kind[T]) Remove(dir, slug string) error {
	if !sanitize.IsSlug(slug) {
		return fmt.Errorf("invalid slug %q", slug)
	}
	path, defined, err := k.find(dir, slug)
	if err != nil {
		return err
	}
	if !defined {
		if _, err := k.read(path); err == nil {
			return nil // it defines another slug
		}
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// find returns the file that defines slug, or the one that a new definition
// would get.
func (k Kind[T]) find(dir, slug string) (path string, defined bool, err error) {
	entries, _, err := k.load(dir)
	if err != nil {
		return "", false, err
	}
	for _, e := range entries {
		if e.slug == slug {
			return e.path, true, nil
		}
	}
	return filepath.Join(dir, slug+".yaml"), false, nil
}
