// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf16"

	"latere.ai/x/pkg/relpath"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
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
	workspace string // the folder of the workspace, without links
	Path      string // from there on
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
	folder, err := isWithinWorkspace(folder, workspace)
	if err != nil {
		return Entry{}, &Refusal{Failure: FailFileOutside, Cause: err}
	}
	workspace, err = filepath.EvalSymlinks(workspace)
	if err != nil {
		return Entry{}, UnreadableFile(err)
	}
	whole := filepath.Join(folder, name)
	if place.IsGitPath(whole) {
		return Entry{}, &Refusal{Failure: FailFileProtected}
	}
	// One folder of the workspace can be in another one.
	for _, own := range b.Folders() {
		if holds, err := relpath.Contains(whole, own); err == nil && holds {
			return Entry{}, &Refusal{Failure: failEntryIsRoot}
		}
	}
	path, err := filepath.Rel(workspace, whole)
	if err != nil {
		return Entry{}, &Refusal{Failure: FailFileOutside, Cause: err}
	}
	return Entry{workspace: workspace, Path: path}, nil
}

// FindEntryAt is [Board.FindEntry] for a whole path.
func (b *Board) FindEntryAt(path, workspace string) (Entry, *Refusal) {
	folder, name := filepath.Split(path)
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

// Change does something in the folder of the workspace. Whatever a path becomes meanwhile, it
// leads to nothing outside of it.
func (e Entry) Change(ctx context.Context, do func(*os.Root) error) error {
	root, err := os.OpenRoot(e.workspace)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }() // nothing was written through it
	_, err = wholefile.WhenFree(ctx.Done(), func() (struct{}, error) { return struct{}{}, do(root) })
	return err
}

// HasRepository reports whether there is git's own data in a folder: a repository in it, or a
// working copy.
func (e Entry) HasRepository(ctx context.Context) (has bool, err error) {
	err = e.Change(ctx, func(root *os.Root) error {
		return fs.WalkDir(root.FS(), filepath.ToSlash(e.Path), func(path string, _ fs.DirEntry, err error) error {
			switch {
			case err != nil:
				return fmt.Errorf("look into %s: %w", path, err)
			case place.IsGitPath(path):
				has = true
				return fs.SkipAll
			}
			return ctx.Err()
		})
	})
	return has, err
}
