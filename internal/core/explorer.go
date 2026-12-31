// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"errors"
	"io/fs"
	"net/url"
	"path/filepath"
	"slices"
	"strings"

	"latere.ai/x/pkg/relpath"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/spec"
)

// What can be wrong with a file that a person opens or saves.
var (
	failFilePathMissing = failure.New(failure.Invalid, "file_path_missing",
		"Choose a file or folder.")
	FailFileOutside = failure.New(failure.Invalid, "file_outside_workspace",
		"This file is outside the workspace and cannot be opened here.")
	FailFileNotFound = failure.New(failure.NotFound, "file_not_found",
		"This file or folder no longer exists. Reload the list.")
	failFileUnreadable = failure.New(failure.Fault, "file_unreadable",
		"This file or folder could not be read. Check its permissions and try again.")
	FailFileProtected = failure.New(failure.Invalid, "file_protected",
		"Files in the .git folder cannot be changed here.")
)

// isWithinWorkspace verifies that requestedPath is workspace or lies inside
// it once symlinks are resolved. This is the primary path-traversal guard for
// the file explorer: all read/write/tree operations pass through it so user
// input cannot escape the workspace, and a symlink inside the workspace
// cannot redirect an operation outside it.
//
// The path need not exist: a file about to be written is judged by the
// directory it will land in. It returns the symlink-resolved path when the
// target or its parent exists, and the cleaned absolute path otherwise.
// Callers can stat or write the returned path directly.
func isWithinWorkspace(requestedPath, workspace string) (string, error) {
	// Resolve before checking containment: cleaning link/.. first changes
	// which file the filesystem addresses. For a new file, resolve its parent
	// so downstream restrictions (including .git protection) see the real path.
	resolved, err := filepath.EvalSymlinks(requestedPath)
	if err != nil {
		parent, name := filepath.Split(requestedPath)
		if dir, parentErr := filepath.EvalSymlinks(parent); parentErr == nil {
			resolved = filepath.Join(dir, name)
		} else {
			resolved, err = filepath.Abs(requestedPath)
			if err != nil {
				return "", errors.New("workspace path not accessible")
			}
		}
	}
	inside, err := relpath.Contains(workspace, resolved)
	if err != nil {
		return "", errors.New("workspace path not accessible")
	}
	if !inside {
		return "", errors.New("path is outside workspace")
	}
	return resolved, nil
}

// opensFilesOf reports whether the files of a folder can be read and changed: those of the
// workspace, and the pages and specs that are kept for it in the app.
func (b *Board) opensFilesOf(folder string) bool {
	return b.repositoryOf(folder) != "" || folder == b.Pages().Dir()
}

// ExplorerPath is a path that a request names, inside a folder whose files can be opened.
type ExplorerPath struct {
	Named string // as the browser knows it, in specs/.archive for an archived spec
	Real  string // without symbolic links
	// Repository takes the changes to it. It is empty for a file that has no versions.
	Repository string
}

// FindPath checks a path from a request and finds the file or folder it stands
// for, which need not exist.
func (b *Board) FindPath(path, folder string) (ExplorerPath, *Refusal) {
	if path == "" || folder == "" {
		return ExplorerPath{}, &Refusal{Failure: failFilePathMissing}
	}
	if !b.opensFilesOf(folder) {
		return ExplorerPath{}, &Refusal{Failure: FailFolderNotInWorkspace}
	}
	if f, found := b.specInsteadOf(path, folder); found {
		return pathOfSpecFile(f)
	}
	found, refused := pathWithin(path, folder)
	found.Repository = b.repositoryOf(folder)
	return found, refused
}

// pathOfSpecFile returns where the file of a spec is.
func pathOfSpecFile(f spec.File) (ExplorerPath, *Refusal) {
	path, refused := pathWithin(f.Abs, f.Versioned())
	path.Repository = f.Versioned()
	return path, refused
}

func pathWithin(path, folder string) (ExplorerPath, *Refusal) {
	resolved, err := isWithinWorkspace(path, folder)
	if err != nil {
		return ExplorerPath{}, &Refusal{Failure: FailFileOutside, Cause: err}
	}
	return ExplorerPath{Named: path, Real: resolved}, nil
}

// FindNamed returns the path that a request names in "workspace", with "path", or with "spec"
// when it is that of a spec and holds wherever its file is.
func (b *Board) FindNamed(query url.Values) (ExplorerPath, *Refusal) {
	address, folder := query.Get("spec"), query.Get("workspace")
	if address == "" {
		return b.FindPath(query.Get("path"), folder)
	}
	f, found := b.findSpec(folder, address)
	if !found {
		return ExplorerPath{}, &Refusal{Failure: FailFileNotFound}
	}
	return pathOfSpecFile(f)
}

// UnreadableFile is the refusal of a file that cannot be read.
func UnreadableFile(err error) *Refusal {
	if errors.Is(err, fs.ErrNotExist) {
		return &Refusal{Failure: FailFileNotFound}
	}
	return &Refusal{Failure: failFileUnreadable, Cause: err}
}

// IsGitPath reports whether p is git's own data or in it. A disk that does not tell capitals
// apart finds that as ".GIT" as well.
func IsGitPath(p string) bool {
	return slices.ContainsFunc(strings.FieldsFunc(p, func(r rune) bool { return r == '/' || r == '\\' }),
		func(part string) bool { return strings.EqualFold(part, ".git") })
}
