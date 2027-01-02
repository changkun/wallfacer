// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package place

import (
	"context"

	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
)

// Targets are the branches of a folder that work goes onto, here and at the remote.
type Targets interface {
	// ID tells the repository of the folder from any other. All folders with files of one repository
	// have the same. A folder that is in none is one by itself.
	ID(ctx context.Context) string
	// Target returns where a branch is, as of the last fetch. Without a name it is the branch that new
	// work goes onto: the one that is checked out or, while none is, the first one of the remote.
	Target(ctx context.Context, branch string) (Target, error)
	// Base finds the commit that work is put on to land on a branch in this way, as of the last fetch.
	// The branch has a name here. syncs is what the task brings together, and nil for all others.
	Base(ctx context.Context, branch string, land shipchoice.Land, syncs *store.Syncs) (Base, error)
	// IsPartOf reports whether a commit is in the history of another one. Unlike [Past.IsIn] it says when
	// it cannot tell, for somebody who would lose or repeat work by a wrong no.
	IsPartOf(ctx context.Context, commit, history string) (bool, error)

	// Bring gets a commit from the remote unless it is here, and reports whether it is here then. It
	// asks for nothing else than the source. A branch that the remote does not have is no error.
	Bring(ctx context.Context, commit string, from Source) (here bool, err error)
	// BeforeMerge returns the commit that a branch was at before the host has merged a pull request into
	// it. merged is what the host has made of it and head its last commit before that. all is false when
	// the pull request did not have the work up to the commit tip, and then nothing else is said.
	BeforeMerge(ctx context.Context, merged, head, tip string) (before string, all bool, err error)

	// Publish brings a commit to a branch of the remote, and makes the branch when there is none. It
	// never overwrites. The error is a [*Refused] when the remote has answered and did not take the
	// commit, which has Moved when the branch has commits that this one is not built on.
	Publish(ctx context.Context, commit, branch string) error
	// Unpublish removes a branch from the remote if it is still at this commit. The hooks of the person
	// do not run.
	Unpublish(ctx context.Context, branch, commit string) error
}

// A Base is where work is put before it lands.
type Base struct {
	Target

	// Commit is the one that the work is put on. It is empty when there is no such branch, and when
	// somebody has to decide first.
	Commit string
	// Syncs reports whether the commit is the one of the remote that the task syncs the branch with. It
	// is false as soon as the branch has that one, or is somewhere else: then the work lands like any
	// other.
	Syncs bool
	// Ahead and Behind count the commits that only the branch here and only that of the remote has.
	// They are there only when both have some and the work goes to both, which a person has to decide.
	Ahead, Behind int
}

// A Source is where the remote has a commit. The zero value is any of its branches.
type Source struct {
	Branch string
	Pull   int // the number of a pull request, whose commits can be on no branch any more
}
