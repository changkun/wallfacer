// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer

import (
	"context"
	"errors"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/pkg/gitremote"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/store"
)

// syncing is a repository that can bring two of its branches together. It does so in a copy in the
// folder temporary.
type syncing struct {
	repository

	temporary string
}

// Sync implements [place.Targets]. Git puts the commits that only the branch here has on the others,
// and a conflict goes to whoever can resolve it.
func (s syncing) Sync(ctx context.Context, what place.Syncing) (place.Exchange, error) {
	folder := string(s.repository)
	at, err := s.look(ctx, what)
	if err != nil {
		return place.Exchange{}, err
	}
	ahead, behind, err := gitbranch.Apart(ctx, folder, at.here, at.there)
	switch {
	case err != nil:
	case behind > 0 && ahead == 0:
		err = gitbranch.Forward(ctx, folder, at.branch, at.there)
	case behind > 0:
		err = gitbranch.Reapply(ctx, folder, at.branch, at.there, s.temporary)
	}
	if _, ok := errors.AsType[*gitbranch.Conflict](err); ok {
		return s.apart(ctx, at, what.Push)
	}
	if err != nil {
		return place.Exchange{}, named(err)
	}
	done := place.Exchange{Got: behind}
	if !what.Push {
		done.Kept = ahead
		return done, nil
	}
	if ahead == 0 {
		return done, nil
	}
	err = refused(gitremote.PushFollowed(ctx, folder))
	if said, ok := errors.AsType[*place.Refused](err); ok && said.Moved {
		return done, place.ErrMoved
	} else if err != nil {
		return done, &place.RemoteFailed{Push: true, Err: err}
	}
	return done, nil
}

// twoSides are a branch here and the one of a remote that it is synced with.
type twoSides struct {
	branch, onto string // the name here, and the ref of the remote
	here, there  string // the last commit of each
}

// look asks the remote what is new there, and says where both sides are then.
func (s syncing) look(ctx context.Context, what place.Syncing) (at twoSides, err error) {
	folder := string(s.repository)
	if stopped, err := s.Unfinished(ctx); err != nil {
		return at, err
	} else if stopped {
		return at, &place.InTheWay{Folder: folder, Busy: true}
	}
	at.branch = what.Branch
	if what.OnMain {
		at.onto = gitbranch.Remote(gitbranch.OfRemote(ctx, folder))
	}
	if what.Branch == "" {
		if at.branch, err = gitref.Branch(ctx, folder); err != nil {
			return at, err
		}
	} else if !what.OnMain {
		at.onto = gitbranch.Remote(gitbranch.Upstream(ctx, folder, what.Branch))
	}
	fetch := s.Fetch
	if at.onto == "" {
		if at.onto, err = gitbranch.Followed(ctx, folder); err != nil {
			return at, err
		}
		fetch = func(ctx context.Context) error { return gitremote.FetchFollowed(ctx, folder) }
	}
	if at.branch == "" || !strings.HasPrefix(at.onto, "refs/remotes/") {
		return at, place.ErrFollowsNone
	}
	if err := fetch(ctx); err != nil {
		return at, &place.RemoteFailed{Err: err}
	}
	if at.here, err = gitref.Tip(ctx, folder, gitbranch.Local(at.branch)); err != nil {
		return at, err
	}
	if at.there, err = gitref.Tip(ctx, folder, at.onto); err != nil {
		return at, err
	}
	if at.here == "" || at.there == "" {
		return at, place.ErrFollowsNone
	}
	return at, nil
}

// apart returns the two sides of a conflict, unless something would be in the way of the result: then
// nobody has to resolve it yet.
func (s syncing) apart(ctx context.Context, at twoSides, push bool) (place.Exchange, error) {
	folder := string(s.repository)
	if err := gitbranch.CanTake(ctx, folder, at.branch, at.there); err != nil {
		return place.Exchange{}, named(err)
	}
	fork, err := gitbranch.Fork(ctx, folder, at.here, at.there)
	if err != nil {
		return place.Exchange{}, err
	}
	return place.Exchange{Fork: fork, Apart: &store.Syncs{
		Folder: folder, Branch: at.branch, Commit: at.here, Onto: at.onto,
		Push: push && strings.HasPrefix(at.onto, gitbranch.Remote("")), // another remote is not pushed to
	}}, nil
}

// named gives an error of git the name that it has at a place.
func named(err error) error {
	if blocked, ok := errors.AsType[*gitbranch.InTheWay](err); ok {
		return &place.InTheWay{Folder: blocked.Folder, Files: blocked.Files, Busy: blocked.Busy, Said: blocked.Said}
	}
	if gone, ok := errors.AsType[*gitbranch.Gone](err); ok {
		return &place.NoBranch{Folder: gone.Repo, Branch: gone.Branch}
	}
	if conflict, ok := errors.AsType[*gitbranch.Conflict](err); ok {
		return &place.Conflict{Files: conflict.Files}
	}
	if errors.Is(err, gitbranch.ErrMoved) {
		return place.ErrMoved
	}
	return err
}
