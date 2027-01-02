// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"errors"
	"io/fs"
	"net/url"
	"path/filepath"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/place"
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

// opensFilesOf reports whether the files of a folder can be read and changed: those of the
// workspace, and the pages and specs that are kept for it in the app.
func (b *Board) opensFilesOf(folder string) bool {
	return b.repositoryOf(folder) != "" || folder == b.Pages().Dir()
}

// ExplorerPath is a path that a request names, inside a folder whose files can be opened.
type ExplorerPath struct {
	Named string // as the browser knows it, in specs/.archive for an archived spec
	// Located is where it is, without symbolic links. What a person does in the explorer goes there,
	// so that no link leads out of the folder.
	place.Located
	Files place.Files // those of Folder
	// Repository takes the changes to it. It is empty for a file that has no versions.
	Repository string
}

// Real returns the whole path without symbolic links.
func (p ExplorerPath) Real() string { return filepath.Join(p.Folder, filepath.FromSlash(p.Name)) }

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
		return b.pathOfSpecFile(f)
	}
	found, refused := b.pathWithin(path, folder)
	found.Repository = b.repositoryOf(folder)
	return found, refused
}

// pathOfSpecFile returns where the file of a spec is.
func (b *Board) pathOfSpecFile(f spec.File) (ExplorerPath, *Refusal) {
	path, refused := b.pathWithin(f.Abs, f.Versioned())
	path.Repository = f.Versioned()
	return path, refused
}

// pathWithin is the guard of everything that is read or saved in the explorer: a path that leads out
// of the folder is refused, by itself or by a link.
func (b *Board) pathWithin(path, folder string) (ExplorerPath, *Refusal) {
	at, err := b.place.Files(folder).Locate(path)
	if err != nil {
		return ExplorerPath{}, &Refusal{Failure: FailFileOutside, Cause: err}
	}
	return ExplorerPath{Named: path, Located: at, Files: b.place.Files(at.Folder)}, nil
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
	return b.pathOfSpecFile(f)
}

// UnreadableFile is the refusal of a file that cannot be read.
func UnreadableFile(err error) *Refusal {
	if errors.Is(err, fs.ErrNotExist) {
		return &Refusal{Failure: FailFileNotFound}
	}
	return &Refusal{Failure: failFileUnreadable, Cause: err}
}
