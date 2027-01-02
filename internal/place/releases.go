// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package place

import (
	"context"
	"errors"
	"time"
)

// Releases are the tags of a folder, the commits that came with each, and what makes the next one.
type Releases interface {
	// Tags returns the tags that are here, the one that was made last first: those in the history
	// of a commit, or all of them without one.
	Tags(ctx context.Context, in string) ([]Tag, error)
	// CommitsIn returns the newest commits of a range, and no more than most. What a merge has brought
	// follows on it, before the older commits of the line that it is on.
	CommitsIn(ctx context.Context, of Range, most int) ([]InRange, error)
	// CountIn returns how many commits a range has.
	CountIn(ctx context.Context, of Range) (int, error)
	// TagsWith returns, by commit, the one of these tags that has it, for those commits that are in
	// one. Of several tags it is the one with the fewest commits after it.
	TagsWith(ctx context.Context, tags []string, commits ...string) (map[string]string, error)

	// IsTagged reports whether there is a tag of this name here. The error is [ErrTagName] when there
	// cannot be one.
	IsTagged(ctx context.Context, tag string) (bool, error)
	// IsAt reports whether a branch is checked out at a commit, and no file that git has was
	// changed since.
	IsAt(ctx context.Context, branch, commit string) (bool, error)
	// MakeTag puts a tag with a message on a commit, and brings it to the remote when there is one.
	// The error is a [*Refused] when the remote does not take it, and then the tag is not here either.
	MakeTag(ctx context.Context, tag, commit, message string) error
	// Release runs the command line with which the repository makes a release, in the folder and as in a
	// terminal of the person, and returns the end of what it has printed, also when it fails. The
	// command has no input. The end of ctx stops it with everything that it has started.
	Release(ctx context.Context, command string) (output string, err error)
}

// ErrTagName is returned for a text that cannot be the name of a tag.
var ErrTagName = errors.New("no tag can have this name")

// A Tag is a name that somebody gave a commit for good.
type Tag struct {
	Name   string
	Commit string
	At     time.Time // when it was made, or the commit when the tag says nothing of it
}

// A Range is the history of a commit, without what is in the history of others.
type Range struct {
	To      string   // the newest commit, which is part of it
	Without []string // the commits whose history is left out, with themselves
}

// InRange is a commit of a [Range].
type InRange struct {
	Hash    string
	Parents []string // the commits that it continues: several for a merge, none for a first one
	Subject string
	Body    string // the message below the subject
	Author  string
	At      time.Time
}

// Past says where commits have got to, and who wrote what. What git cannot answer is a no where there
// is no error.
type Past interface {
	// Main is the main branch of the remote, as of the last fetch. Without a remote it is the branch
	// that is checked out.
	Main(ctx context.Context) string
	// Tips returns where a branch is, here and at the remote.
	Tips(ctx context.Context, branch string) (Tips, error)
	// IsIn reports whether a commit is in the history of another one.
	IsIn(ctx context.Context, commit, history string) bool
	// IsOn reports whether a branch that is here has a commit.
	IsOn(ctx context.Context, commit, branch string) bool
	// IsSent reports whether a branch of the remote has a commit, as of the last fetch.
	IsSent(ctx context.Context, commit, branch string) bool
	// Hashes returns the whole history of the commit that is checked out, from the newest to the
	// oldest.
	Hashes(ctx context.Context) ([]string, error)

	// FilesAt returns all files that a commit has in this folder, by their paths in it. Where the folder
	// is not the top of its repository, [Committed.All] has others.
	FilesAt(ctx context.Context, commit string) ([]string, error)
	// TextsIn returns the files in a folder that a commit has, without those further below, whose
	// name has one of these endings, such as ".md". It has their content by their paths, and nothing
	// when there is no such folder. The paths begin at the top of the repository.
	TextsIn(ctx context.Context, commit, folder string, endings ...string) (map[string]string, error)
	// Writers returns the commits that wrote the lines of a file from one to another, as a commit
	// has it, or without one as it is now. There are none when a line is not committed.
	Writers(ctx context.Context, file string, from, to int, at string) ([]string, error)
	// Touched returns the newest commits of the folder, and no more than most, with the files that each
	// has changed. Left out are the files that are gone by now, or are not as they were committed.
	Touched(ctx context.Context, most int) ([]Touch, error)
	// Patch returns what is different in a later commit, in the whole repository. Without a first
	// commit, that is everything. It is as git writes it, and its end is missing when it is cut, because
	// nobody reads that much.
	Patch(ctx context.Context, from, to string) (patch string, cut bool, err error)
}

// Tips are the commits that a branch is at, each empty where there is none of this name.
type Tips struct {
	Here   string
	Remote string // as of the last fetch
}

// A Touch is a commit with the files that it has changed.
type Touch struct {
	Hash    string
	At      time.Time
	Message string // all of it, with the subject
	Files   []string
}
