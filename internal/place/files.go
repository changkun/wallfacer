// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package place

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"strings"
)

// Files are the files of a folder as they are now, whether or not git knows them. A file is named
// by its path in the folder, with slashes, as [fs.ValidPath] has it, and "." is the folder itself.
// An error names a file as the place does, by its whole path there.
type Files interface {
	ReadsFiles
	ArrangesFiles
	WritesFiles
}

// ReadsFiles has the files of a folder for everybody who reads in the standard library, such as
// [fs.Glob]. To go through a folder there is [Walk]. Where a link on the way or at the end leads, is
// followed, also out of the folder. Who was given a path by somebody else asks [ReadsFiles.Locate]
// first.
type ReadsFiles interface {
	// Open is what makes these an [fs.FS]. Who wants a text takes ReadFile.
	//
	// For: the functions of io/fs, which have another method for all that they are used for here.
	fs.FS
	// Stat describes what is there.
	//
	// For: a file before it is shown, the folder of one that is saved, the streams of the explorer,
	// comments, the programs of a preview, and the links and dependencies of specs.
	Stat(name string) (fs.FileInfo, error)
	// Lstat describes what is there, and a link as one.
	//
	// For: specs, which are not moved over a link and not written through one; Walk.
	Lstat(name string) (fs.FileInfo, error)
	// ReadDir returns what is in a folder, by name.
	//
	// For: the list of the explorer, its stream of changed folders, and the tree of specs.
	ReadDir(name string) ([]fs.DirEntry, error)
	// Entries is ReadDir for a folder that is made when its first file is: without one there are
	// none. A file in its place, or in the place of a folder above it, is an error. The error of ReadDir
	// does not tell the two apart: Windows calls a folder missing when a file is in its place, and that
	// file can be above this folder, where nobody else can look.
	//
	// For: the folder of the specs, in their tree and in the choice of where a new one goes.
	Entries(name string) ([]fs.DirEntry, error)
	// ReadFile returns a file that is not half written when somebody else replaces it as a whole.
	//
	// For: the explorer, who changed the lines of a file, comments, and every text of a spec.
	ReadFile(name string) ([]byte, error)

	// Locate finds the file or folder that a path means, which somebody has written as a whole path
	// of the place. The path can lead to the folder by another way than the one that the folder was
	// named by, and its end need not exist: a new file is judged by the folder that it gets into. It is
	// an error when it leads out of the folder, with all links followed.
	//
	// For: every path that the explorer gets from a browser, the files with comments, the commit of a
	// saved file, and whether one folder of a workspace is in another one.
	Locate(path string) (Located, error)
	// Watch sends a value after a file has changed, until ctx ends, and one for several changes that
	// follow each other at once. It misses none that comes after it has returned. A place that cannot
	// watch has an error, and a system can leave out a change, so the caller looks now and then.
	//
	// For: the file that is open in the explorer.
	Watch(ctx context.Context, name string) (changed <-chan struct{}, err error)
}

// A Located is where something is, with no link on the way.
type Located struct {
	Folder string // the one that was asked, for [Place.Files]
	Name   string // in this folder
}

// ArrangesFiles changes what a person points at in a list of files. Whatever a link on the way leads
// to, and whatever becomes of the way meanwhile, nothing outside of the folder is touched. A link at
// the end is changed itself, and not what it leads to. The end of ctx ends the wait for a program that
// has the file for itself.
//
// The error is [fs.ErrNotExist] when something on the way is not there, and a [*NameTooLong] when the
// disk takes no name of this length.
type ArrangesFiles interface {
	// MakeFile makes an empty file. The error is [fs.ErrExist] when something has the name.
	//
	// For: a new file in the explorer.
	MakeFile(ctx context.Context, name string) error
	// MakeFolder makes a folder in one that is there. The error is [fs.ErrExist] when something has
	// the name.
	//
	// For: a new folder in the explorer.
	MakeFolder(ctx context.Context, name string) error
	// Rename gives a file or folder another name. The error is [fs.ErrExist] when something else has
	// it. A name that differs in capitals alone can be that of the file itself.
	//
	// For: the explorer.
	Rename(ctx context.Context, from, to string) error
	// Delete deletes a file or folder for good. A folder with something in it goes only when contents
	// is set, and otherwise the error is [ErrNotEmpty]. One that has a repository, or a working copy
	// of one, never goes, and the error is [ErrHasRepository]. It is a [*HalfDeleted] when only a part
	// is gone.
	//
	// For: the explorer.
	Delete(ctx context.Context, name string, contents bool) error
}

// WritesFiles writes files that Wallfacer names itself, or that were located before. Links on the way
// are followed, also out of the folder. One at the end is replaced, moved or deleted itself. Nobody
// reads a file that is half replaced. Nothing ends it in the middle, so that several files are changed
// together or not at all.
type WritesFiles interface {
	// Write puts a file in the place of the one that is there, and keeps its permissions. Without one
	// it makes it, in a folder that is there.
	//
	// For: a file that is saved in the explorer.
	Write(name string, content []byte) error
	// WriteSync is Write for a file that is there after a crash of the computer as well. It has the
	// permissions of a new one.
	//
	// For: the roadmap of specs, when it gets a row or the text of another one.
	WriteSync(name string, content []byte) error
	// Replace writes files that are there, all of them or none, and keeps their permissions. The error
	// is a [*NotWritten].
	//
	// For: every change to specs, with the texts that link to them.
	Replace(files map[string][]byte) error
	// Add writes files that are not there, all of them or none, with the folders that they need. It
	// returns the files and folders that it has made, in an order in which Remove takes them. The error
	// is a [*NotWritten], and [fs.ErrExist] when something has one of the names.
	//
	// For: a new spec, and the specs that move from the app into the repository.
	Add(files map[string][]byte) (made []string, err error)
	// Move gives files other paths, by the old one, all of them or none, and makes the folders that they
	// need. The error is a [*Taken] when something is at one of the new paths.
	//
	// For: a spec that goes to the archive or comes back, with what belongs to it.
	Move(moved map[string]string) error
	// Remove deletes files, and each folder among them in which nothing is left then. One with
	// something in it stays, which is no error. It goes on when a file cannot be deleted.
	//
	// For: the old files and the empty folders of specs that have moved, and what Add has made when
	// the rest of a move fails.
	Remove(names ...string) error
}

var (
	// ErrNotEmpty is returned for a folder that has something in it.
	ErrNotEmpty = errors.New("the folder is not empty")
	// ErrHasRepository is returned for a folder that has a repository in it, with all that is only
	// there.
	ErrHasRepository = errors.New("the folder has a repository")
)

// NameTooLong is why the disk has not taken a name.
type NameTooLong struct{ Err error }

func (n *NameTooLong) Error() string { return n.Err.Error() }

func (n *NameTooLong) Unwrap() error { return n.Err }

// HalfDeleted is why a part of a folder is still there, after the rest was deleted.
type HalfDeleted struct{ Err error }

func (h *HalfDeleted) Error() string { return h.Err.Error() }

func (h *HalfDeleted) Unwrap() error { return h.Err }

// NotWritten is why none of several files was written.
type NotWritten struct {
	Name string // the one that failed
	Err  error  // with what could not be put back
}

func (n *NotWritten) Error() string { return n.Err.Error() }

func (n *NotWritten) Unwrap() error { return n.Err }

// Taken is why no file was moved: something is where one of them should go.
type Taken struct{ From, To string }

func (*Taken) Error() string { return "a file is already there" }

// Walk is [fs.WalkDir] for a folder that can be a link itself. It does not go into one, as into none
// below it, and do gets the link alone.
//
// For: the files that a prompt can name, and what is among the specs and in their archive.
func Walk(in ReadsFiles, root string, do fs.WalkDirFunc) error {
	info, err := in.Lstat(root)
	if err == nil && info.IsDir() {
		return fs.WalkDir(in, root, do)
	}
	var entry fs.DirEntry
	if err == nil {
		entry = fs.FileInfoToDirEntry(info)
	}
	if err = do(root, entry, err); errors.Is(err, fs.SkipDir) || errors.Is(err, fs.SkipAll) {
		return nil
	}
	return err
}

// IsGitPath reports whether p is git's own data or in it. A disk that does not tell capitals
// apart finds that as ".GIT" as well.
func IsGitPath(p string) bool {
	return slices.ContainsFunc(strings.FieldsFunc(p, func(r rune) bool { return r == '/' || r == '\\' }),
		func(part string) bool { return strings.EqualFold(part, ".git") })
}
