// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package place is the border between what Wallfacer decides and where the code is.
//
// The core asks a [Place] what git knows of a folder, what is in its files and what a task has changed,
// and has agents work, and hooks and other commands run there. It never opens a repository or a file of
// one, and starts no program itself. So it is the same whether the code is beside it or on another
// machine. [latere.ai/x/wallfacer/internal/place/computer] is this computer, and so far the only place.
package place

import (
	"context"

	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
)

// A Place is where the code of a workspace is, and the work of its tasks.
type Place interface {
	Agents
	Checks
	Commands
	Copies
	TaskFolders

	// Repository returns a folder as git knows it. It is one of a workspace, or one of Wallfacer
	// itself with versions, and can be in no repository.
	Repository(folder string) Repository
	// Files returns the files of a folder, which need not exist.
	Files(folder string) Files
	// Work returns what was done for a task, in all folders of its workspace.
	Work(task *store.Task) Work
}

// A Repository is a folder as git knows it: what is in its commits, which branch of it is checked
// out, and what its remote has.
type Repository interface {
	Versions
	Past
	Releases
	Keys
	Targets

	// Exists reports whether the folder is in a repository at all, which git works with.
	Exists() bool
	// State says as much as can be read at once, without asking the remote. It reports false
	// for a folder that is in no repository.
	State(ctx context.Context) (State, bool)
	// Unfinished reports whether a rebase, a merge or the like stopped in the middle and waits for
	// the person.
	Unfinished(ctx context.Context) (bool, error)

	// Branch is the one that is checked out, and empty when none is.
	Branch(ctx context.Context) (string, error)
	// Branches are those that are here, by their names.
	Branches(ctx context.Context) ([]string, error)
	// IsMain reports whether a branch is the main one.
	IsMain(ctx context.Context, branch string) bool
	// Switch checks out a branch, and makes it first when create is set. When git does not do it,
	// the error is a [Refused].
	Switch(ctx context.Context, branch string, create bool) error

	// HasRemote reports whether there is a remote. Without one, Refresh and Push do nothing.
	HasRemote(ctx context.Context) bool
	// Address is where the remote is, as git reaches it, and empty when there is none. It can have the
	// password of a person in it. It takes no ctx, because a caller who has gone meanwhile would hear that
	// there is no remote.
	Address() string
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
	// Moved reports that the remote has something else by now than what was known of it here. Another try
	// can succeed once that was looked at.
	Moved bool
	Err   error
}

func (r *Refused) Error() string { return r.Err.Error() }

func (r *Refused) Unwrap() error { return r.Err }

// Work is what was done for one task. Its files can be away: then they are in git, and are
// written again when an agent needs them.
type Work interface {
	CopiedWork
	WorkToLand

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
