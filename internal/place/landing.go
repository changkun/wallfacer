// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package place

import (
	"context"
	"errors"

	"latere.ai/x/wallfacer/internal/look"
)

// The work of a task gets to its branch in several steps, and each is a call here. Between two of them
// a person, a hook or an agent can have a say, or the server stores how far it has come. What follows
// without that is one step.

// Landing is what is done to a copy whose work is to go somewhere else: it is committed, put on what
// others have done meanwhile, and given to the folder of the person or to another copy.
type Landing interface {
	// Pending makes what is not committed ready for a commit, and returns how much has changed in which
	// files, for somebody who writes the message. It is empty when there is nothing to commit. So a
	// caller with several copies knows that all can be read before one of them gets a commit.
	Pending(ctx context.Context) (stat string, err error)
	// Save commits what [Landing.Pending] has made ready, in the name of the person. hooks has those
	// of the repository run before. The error is a [*Refused], and the changes stay as they are.
	Save(ctx context.Context, message string, hooks bool) error
	// ReturnTo puts the branch of the task on the last commit, when an agent has left it. The error is
	// [ErrLeftBranch] when the branch has other commits. It does nothing for a plain copy.
	ReturnTo(ctx context.Context, branch string) error
	// Abandon ends what has stopped in the middle, and puts back what was there before it began. What was
	// not committed stays.
	Abandon(ctx context.Context) error

	// Author is the name that a commit in the copy is from, and empty when git has none. It can be one
	// that git has from the computer, which [Versions.Person] leaves out.
	Author(ctx context.Context) string
}

// WorkToLand is what is asked of the work of a task on its way to its branch.
type WorkToLand interface {
	// OnTarget reports whether the target has all commits of the work in a folder, here or at the remote.
	// What an agent has pushed or fetched itself counts. It is false when the target is gone.
	OnTarget(ctx context.Context, folder string) (bool, error)
	// Incoming counts the commits that the work in a folder gets when it is put on this one. It is asked
	// before that. A plain copy gets none.
	Incoming(ctx context.Context, folder, commit string) (int, error)
	// OnlyMerged reports whether the files in a folder have gone from one snapshot to a later one only
	// because the work is built on a later commit of its target now. head is the last commit that it had
	// at the first one.
	OnlyMerged(ctx context.Context, folder, head, before, after string) (bool, error)
	// LookAt returns the changes to the files that paths name, for a person to look at. They are those
	// since a commit, or without one since the work has begun, committed or not. There are none where
	// there is no copy any more.
	LookAt(ctx context.Context, folder, since string, paths look.Paths) ([]look.File, error)
}

// ErrLeftBranch is returned for a copy that is not on the branch of its task, when that has commits
// which the copy does not have.
var ErrLeftBranch = errors.New("the worktree has left its branch, which has other commits")
