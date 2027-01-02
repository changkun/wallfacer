// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package place

import "context"

// Committed is what the commits of a folder have, for somebody who reads it and is not to reach
// anything else. All of it comes out of the repository: no file of the computer is read, not one that
// lies in the folder either, and no link is followed.
type Committed interface {
	// Entry returns what a commit has at a path that begins at the top of the repository, whichever
	// folder of it this one is. The top itself is ".". The error is [fs.ErrNotExist] when nothing
	// is there, or something without a content, such as a repository inside this one.
	Entry(ctx context.Context, commit, path string) (Entry, error)
	// All returns all files that a commit has in this folder. Their paths begin here, and not at the
	// top of the repository.
	All(ctx context.Context, commit string) ([]string, error)
	// Find returns the lines in the files of a commit that have some words, for somebody who reads
	// them, as "path:line:text". It looks where All does, with the same paths. The words are no
	// pattern, and files that are no text are left out.
	Find(ctx context.Context, commit, words string) ([]string, error)
	// Fork returns the last commit that two histories have in common. It is an error when they have
	// none.
	Fork(ctx context.Context, one, other string) (string, error)
	// Diff returns all that is different in a later commit, however long that is, in the whole
	// repository and as git writes it. [Versions.Compare] is for what a person looks at.
	Diff(ctx context.Context, from, to string) (string, error)
}

// An Entry is a file or a folder of a commit.
type Entry struct {
	IsFolder bool
	Names    []string // of what is in the folder
	Text     []byte   // of the file, and of a link where it leads to
}
