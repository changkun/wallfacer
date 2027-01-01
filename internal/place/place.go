// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package place is the border between what Wallfacer decides and where the code is.
//
// The core asks a [Place] what git knows of a folder and what a task has changed, and never
// opens a repository itself. So it is the same whether the code is beside it or on another
// machine. [latere.ai/x/wallfacer/internal/place/computer] is this computer, and so far the only
// place.
package place

import (
	"context"
	"time"

	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
)

// A Place is where the code of a workspace is, and the work of its tasks.
type Place interface {
	// Repository returns a folder of a workspace as git knows it. The folder can be in no
	// repository.
	Repository(folder string) Repository
	// Work returns what was done for a task, in all folders of its workspace.
	Work(task *store.Task) Work
}

// A Repository is a folder of a person, with the branch that they have checked out in it.
type Repository interface {
	// Exists reports whether the folder is in a repository at all, which git works with.
	Exists() bool
	// State says as much as can be read at once, without asking the remote. It reports false
	// for a folder that is in no repository.
	State(ctx context.Context) (State, bool)
	// Branch is the one that is checked out, and empty when none is.
	Branch(ctx context.Context) (string, error)
	// Branches are those that are here, by their names.
	Branches(ctx context.Context) ([]string, error)
	// IsMain reports whether a branch is the main one.
	IsMain(ctx context.Context, branch string) bool
	// Switch checks out a branch, and makes it first when create is set. When git does not do it,
	// the error is a [Refused].
	Switch(ctx context.Context, branch string, create bool) error
	// Unfinished reports whether a rebase, a merge or the like stopped in the middle and waits for
	// the person.
	Unfinished(ctx context.Context) (bool, error)
	// HasCommit reports whether there is anything to work on.
	HasCommit() bool
	// Commit returns the commit that a name or a hash stands for, and nothing when it is not here.
	Commit(ctx context.Context, name string) (string, error)
	// Uncommitted counts the files with changes that are in no commit.
	Uncommitted(ctx context.Context) (int, error)
	// Save commits files as they are, and runs no hook of the repository.
	Save(ctx context.Context, message string, files ...string) error
	// History says who changed the lines of a file in this folder last. It has none for a file that
	// git does not track.
	History(ctx context.Context, file string) (History, error)

	// HasRemote reports whether there is a remote. Without one, Refresh and Push do nothing.
	HasRemote(ctx context.Context) bool
	// Refresh gets the new commits of the branch that the one of the person follows, if it
	// follows any. It never asks the person for anything.
	Refresh(ctx context.Context) error
	// Fetch gets what is new at the remote.
	Fetch(ctx context.Context) error
	// FetchCommits gets these commits, which may be on no branch.
	FetchCommits(ctx context.Context, commits ...string) error
	// HasTag reports whether the remote has a tag.
	HasTag(ctx context.Context, tag string) (bool, error)
	// Push brings the branch that is checked out to the one that it follows.
	Push(ctx context.Context) error
}

// A State is what git says about a folder.
type State struct {
	Branch string // the one that is checked out; empty when none is
	Remote string // the address of the remote
	// Follows reports whether the branch follows one of the remote. The rest is known only then,
	// as of the last fetch.
	Follows       bool
	Ahead, Behind int    // commits that only one of the two has
	Main          string // the main branch of the remote
	BehindMain    int    // commits that it has and the branch has not
}

// Refused is what git said when it did not do what a person asked for.
type Refused struct {
	Output string // all that it printed
	Err    error
}

func (r *Refused) Error() string { return r.Err.Error() }

func (r *Refused) Unwrap() error { return r.Err }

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

// Work is what was done for one task. Its files can be away: then they are in git, and are
// written again when an agent needs them.
type Work interface {
	// Patches are the changes in each folder, in the order of their paths and without those
	// that the task left as they were: while there is a working copy what it has now, and
	// afterwards what was recorded when the task ended.
	Patches(ctx context.Context) ([]Patch, error)
	// Has reports whether there is a working copy of a folder that can be compared with its
	// repository.
	Has(folder string) bool
	// Lost returns the folders whose working copy is gone for good.
	Lost() []string
	// Unfinished reports whether git stopped in the middle in one of the working copies, and waits
	// for somebody to go on.
	Unfinished(ctx context.Context) (bool, error)
	// InConflict returns the files that git could not merge.
	InConflict(ctx context.Context) ([]string, error)
	// Behind counts the commits that the target has in a folder and the work has not, as of the
	// last fetch. It is asked only where Has reports true.
	Behind(ctx context.Context, folder string, land shipchoice.Land) (int, error)
	// Dir is where the files of a folder are, and empty while they are away.
	Dir(folder string) string
}

// A Patch is what a task changed in one folder of its workspace.
type Patch struct {
	Folder string
	Diff   string // as git writes it
}
