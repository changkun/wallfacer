// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package place

import (
	"context"
	"errors"
	"strings"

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
	// Without a name the branch is that of Target. syncs is what the task brings together, and nil for
	// all others.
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

	// Sync brings a branch of the person together with one of a remote: it gets the commits that are
	// new there and puts those that only the branch here has on top of them. The folder of the person
	// changes only at the end.
	//
	// What it returns counts also with an error. That is [ErrFollowsNone], a [*RemoteFailed], an
	// [*InTheWay], or [ErrMoved] when somebody has moved one of the two meanwhile, and then another try
	// can succeed. When only the remote has not taken the commits, the branch here has what came from
	// there. In all other cases it is as it was.
	Sync(ctx context.Context, what Syncing) (Exchange, error)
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

// Syncing says which branches [Targets.Sync] brings together.
type Syncing struct {
	// Branch is the one here, with the one that it has at the remote. Empty, it is the one that is
	// checked out, with the one that it follows.
	Branch string
	OnMain bool // the other one is the main branch of the remote
	Push   bool // the remote gets the commits that only the branch here has; it is checked out then
}

// An Exchange is what [Targets.Sync] has done.
type Exchange struct {
	Got  int // the commits that came from the remote
	Kept int // those that only the branch here has, because nothing was to be pushed
	// Apart are the two sides when they conflict, for a task that brings them together. Nothing was
	// changed then, and nothing of the person is in the way of the result.
	Apart *store.Syncs
	// Fork is the last commit that both sides have in common, when they conflict.
	Fork string
}

var (
	// ErrMoved is returned when a branch or a folder has got something that the work is not built on,
	// since the work was put on it.
	ErrMoved = errors.New("the branch has moved")
	// ErrFollowsNone is returned for a branch that follows none of a remote.
	ErrFollowsNone = errors.New("the branch follows none of a remote")
)

// InTheWay is what the person has in a folder that keeps its branch from moving. Nothing was changed.
type InTheWay struct {
	Folder string   // where the branch is checked out, which can be another one than was asked
	Files  []string // changed there and not committed, as far as git has named them
	Busy   bool     // the person is in the middle of a rebase, a merge or a search with bisect
	Said   string   // what git said
}

func (e *InTheWay) Error() string {
	switch {
	case e.Busy:
		return "the branch is in use by git in " + e.Folder
	case len(e.Files) > 0:
		return "uncommitted changes in " + e.Folder + ": " + strings.Join(e.Files, ", ")
	default:
		return "git does not move the branch in " + e.Folder + ": " + e.Said
	}
}

// RemoteFailed is why a sync has ended at the remote: it did not answer, or it did not take the
// commits. In the second case the branch here has what came from there.
type RemoteFailed struct {
	Push bool // it was to take the commits
	Err  error
}

func (e *RemoteFailed) Error() string { return e.Err.Error() }

func (e *RemoteFailed) Unwrap() error { return e.Err }
