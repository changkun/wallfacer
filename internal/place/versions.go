// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package place

import (
	"context"
	"crypto/sha256"
	"errors"
	"time"
)

// Versions are the commits of a folder, and the files in them. Every file is named by its path in
// the folder, with slashes, and a commit by its hash or what else git takes for one, such as HEAD.
// A hash with a ^ behind it is the commit before.
type Versions interface {
	Committed

	// Keep makes the folder a repository of Wallfacer's own, unless it is one, which begins with a
	// commit of this message. No hook and no signature of the person counts in it.
	Keep(ctx context.Context, begin string) error
	// Person is who works in the folder.
	Person(ctx context.Context) Person

	// HasCommit reports whether there is anything to work on.
	HasCommit() bool
	// Commit returns the hash of a commit, and nothing when it is not here.
	Commit(ctx context.Context, name string) (string, error)
	// First returns the commit with which the history begins, and nothing when there is none.
	First(ctx context.Context) (string, error)
	// Log returns the commits that are asked for, from the newest to the oldest. There are none where
	// nothing was committed.
	Log(ctx context.Context, which Which) ([]Logged, error)
	// Text returns a file as a commit has it.
	Text(ctx context.Context, commit, file string) ([]byte, error)
	// TopText returns a file at the top of the repository, whichever folder of it this one is, as a
	// commit has it. Without a commit it is the one that lies in the folder, for a folder that is in no
	// repository. The error is [fs.ErrNotExist] when there is none, [ErrNoFile] when it is a folder or
	// a link, and a [*TooLong] when it has more than most bytes.
	TopText(ctx context.Context, commit, name string, most int) ([]byte, error)
	// Added returns the files at and below a path that a commit has added.
	Added(ctx context.Context, commit, path string) ([]string, error)
	// Compare returns what is different in a later commit, in these files or in all. Without a
	// first commit, that is everything.
	Compare(ctx context.Context, from, to string, files ...string) (Comparison, error)
	// History says who changed the lines of a file last. It has none for a file that git does not
	// track.
	History(ctx context.Context, file string) (History, error)

	// Uncommitted counts the files with changes that are in no commit.
	Uncommitted(ctx context.Context) (int, error)
	// Edited returns the files at and below some paths with changes that are in no commit. There are
	// none outside of a repository.
	Edited(ctx context.Context, paths ...string) ([]Edited, error)
	// Outline says in a few lines for somebody who reads it how much has changed in these files
	// since the last commit, and which are new.
	Outline(ctx context.Context, files ...string) string
	// Files returns those that git has or would take, whose name has an ending such as ".md".
	Files(ctx context.Context, ending string) ([]string, error)
	// Ignores reports whether git is told to take no notice of a file.
	Ignores(ctx context.Context, file string) bool

	// Save makes a commit and returns the files that it has changed. Without a change, and outside
	// of a repository, it makes none.
	Save(ctx context.Context, what Saving) ([]string, error)
	// Revert undoes a commit in a new one and returns the files that it has changed. What a person
	// has edited in them is put back on top. The error is ErrChangedSince or ErrEditsStashed when
	// that is the reason.
	Revert(ctx context.Context, commit, message string) ([]string, error)
}

var (
	// ErrChangedSince is returned when a commit cannot be undone, because its files were changed
	// after it. Nothing was changed.
	ErrChangedSince = errors.New("the files were changed after the commit")
	// ErrEditsStashed is returned when a commit was undone and what the person had edited in its
	// files does not fit any more. It is in the newest entry of the stash.
	ErrEditsStashed = errors.New("uncommitted edits are kept in the stash")
	// ErrNoFile is returned for what has the name of a file and is none.
	ErrNoFile = errors.New("this is no regular file")
)

// TooLong is why a text was not read.
type TooLong struct {
	Version string // tells this version of the file from any other one
}

func (*TooLong) Error() string { return "the file is too long" }

// A Person is who works in a folder, by the name and the address that git has for them there. What
// git does not have is empty.
type Person struct{ Name, Email string }

// Which says which commits [Versions.Log] returns. What is empty leaves none out.
type Which struct {
	Line          string    // a line of the message begins with it
	Path          string    // changed something at or below it
	After, Before time.Time // when it was made
	Most          int       // no more than these
}

// Logged is a commit as the log has it.
type Logged struct {
	Hash    string
	Before  string // the commit that it continues, or "" for a first one
	At      time.Time
	Subject string
	Message string // all of it, with the subject
}

// A Comparison is what is different between two commits.
type Comparison struct {
	Files []string // all that are different
	Patch string   // as git writes it, of no more than anybody reads
	Cut   bool     // the patch is longer, and its end is missing
}

// Edited is a file with changes that are in no commit.
type Edited struct {
	File    string
	Content [sha256.Size]byte // of what it has now, and zero when it is deleted
}

// Saving is what goes into a commit.
type Saving struct {
	By      Person // who it is from, and whoever works in the folder when it is empty
	Message string
	Files   []string // that are committed as they are, deleted ones too
	Edit    Edit     // that is made to other files
	NoHooks bool     // the hooks of the repository do not run
}

// An Edit is a change to files that can be made to any version of them. Somebody has made it to the
// files on disk already. A commit makes it to the files of the last one, and so has nothing of what
// the person has changed beside it.
type Edit struct {
	// Paths are the files and folders that the edit looks at or moves.
	Paths []string
	// Moved has the new path of each file that gets one, by the old one.
	Moved map[string]string
	// Texts gets the content of the files, by the old path, and returns the content of those
	// that are different after the edit, by the new path. A file that is not in a version is
	// not in what it gets, and one that is there can differ from the file on disk.
	Texts func(texts map[string]string) map[string]string
}

// A History says who changed the lines of a file last, from the first line to the last one.
type History struct {
	Commits []Commit
	Lines   []Lines
}

// A Commit is one that changed a line.
type Commit struct {
	Hash    string
	Author  string
	IsYou   bool // the author is the person who works in the folder
	At      time.Time
	Subject string
}

// Lines follow each other and were changed by one commit. The first line of a file is 1.
type Lines struct {
	From, To int
	Commit   int // the place in [History.Commits], or -1 for lines that are not committed
}
