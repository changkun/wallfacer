// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf16"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/place"
)

// What can be wrong with a new name, or in the way of a change.
var (
	FailEntryName = failure.New(failure.Unprocessable, "file_name_invalid",
		"This name is too long or has a character that a name cannot have, such as a slash.")
	failEntryIsRoot = failure.New(failure.Conflict, "file_is_workspace_folder",
		"This is a folder of the workspace. Change it in the workspace settings.")
)

// An Entry is a file, a folder or a link, by its name in the folder that has it. Links on the
// way to it are resolved and it is not itself, so that a link is renamed or deleted and never
// what it leads to.
type Entry struct {
	Files place.Files // of the folder of the workspace, without links
	Name  string      // from there on
}

// FindEntry finds what a request names in a folder of the workspace, which need not exist, and
// refuses what may not be changed: git's own data, and the folders of the workspace themselves.
// The pages that Wallfacer keeps are not files of the workspace, and have a route of their own.
func (b *Board) FindEntry(folder, name, workspace string) (Entry, *Refusal) {
	switch {
	case folder == "" || name == "" || workspace == "":
		return Entry{}, &Refusal{Failure: failFilePathMissing}
	case !b.HasFolder(workspace):
		return Entry{}, &Refusal{Failure: FailFolderNotInWorkspace}
	case !isEntryName(name):
		return Entry{}, &Refusal{Failure: FailEntryName}
	case b.HasFolder(filepath.Join(folder, name)):
		return Entry{}, &Refusal{Failure: failEntryIsRoot}
	}
	at, err := b.place.Files(workspace).Locate(folder)
	if err != nil {
		return Entry{}, &Refusal{Failure: FailFileOutside, Cause: err}
	}
	at.Name = path.Join(at.Name, name)
	whole := filepath.Join(at.Folder, filepath.FromSlash(at.Name))
	if place.IsGitPath(whole) {
		return Entry{}, &Refusal{Failure: FailFileProtected}
	}
	// One folder of the workspace can be in another one.
	for _, own := range b.Folders() {
		if _, err := b.place.Files(whole).Locate(own); err == nil {
			return Entry{}, &Refusal{Failure: failEntryIsRoot}
		}
	}
	return Entry{Files: b.place.Files(at.Folder), Name: at.Name}, nil
}

// FindEntryAt is [Board.FindEntry] for a whole path.
func (b *Board) FindEntryAt(whole, workspace string) (Entry, *Refusal) {
	folder, name := filepath.Split(whole)
	return b.FindEntry(folder, name, workspace)
}

// longestOnWindows is how long a name can be on every disk of Windows. Other systems are asked, as
// their disks differ, and have an error for it; Windows only says that something about it is wrong.
const longestOnWindows = 255

// isEntryName reports whether name can be the name of a file, and is no path.
func isEntryName(name string) bool {
	never := `/\`
	if runtime.GOOS == "windows" {
		never += `<>:"|?*`
		if strings.TrimRight(name, ". ") != name {
			return false // Windows drops them, and the file has another name
		}
		if len(utf16.Encode([]rune(name))) > longestOnWindows {
			return false
		}
	}
	return name != "." && filepath.IsLocal(name) &&
		!strings.ContainsFunc(name, func(r rune) bool { return r < ' ' || strings.ContainsRune(never, r) })
}
