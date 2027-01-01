// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"strings"
	"sync"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/pkg/gitremote"
)

// A BranchSync brings a branch of the person together with one of a remote.
type BranchSync struct {
	Workspace string // the key of the one whose hooks count
	Folder    string
	// Branch is the one to sync, with that of the same name on the remote. Empty, it is the one
	// that is checked out, with the one that it follows.
	Branch string
	// OnMain puts the commits on the main branch of the remote, and not on the one that the branch
	// follows.
	OnMain bool
	// Push has the remote get the commits that only the branch here has. It is for the branch that
	// is checked out.
	Push bool
	// Begin makes the task for a conflict and has it land. The copy belongs to the task then, also
	// when that fails.
	Begin func(ctx context.Context, work SyncWork) error
}

// Synced is what a [BranchSync] has come to.
type Synced struct {
	Got  int       // the commits that came from the remote
	Kept int       // those that only the branch here has, because the sync does not push
	Task uuid.UUID // the one that resolves the conflict, or zero; the branch is as it was until it lands
}

// SyncStep is a part of a sync that can fail for a reason that a person knows more about.
type SyncStep string

// The steps of a sync.
const (
	SyncTurn  SyncStep = "turn"  // work lands on the branch, and does not end soon
	SyncFetch SyncStep = "fetch" // the remote does not answer
	SyncPush  SyncStep = "push"  // the remote does not take the commits
)

// A SyncError is a step of a sync that has failed. The branch here is as it was, unless the step
// is SyncPush: then it has what came from the remote.
type SyncError struct {
	Step SyncStep
	Err  error
}

func (e *SyncError) Error() string { return string(e.Step) + ": " + e.Err.Error() }

func (e *SyncError) Unwrap() error { return e.Err }

var (
	// ErrSyncs is returned for a repository that is being synced.
	ErrSyncs = errors.New("the repository is being synced")
	// ErrFollowsNone is returned for a branch that follows none of a remote.
	ErrFollowsNone = errors.New("the branch follows none of a remote")
)

// SyncBranch gets the commits of the remote, puts those that only the branch here has on top of
// them, and pushes. Git does all of that alone, and the folder of the person changes only at the
// end: it is a [*gitbranch.InTheWay] when their changes without a commit do not let it. When there
// are conflicts, a task resolves them, and the branch gets both sides when that lands.
func (r *Runner) SyncBranch(ctx context.Context, s BranchSync) (done Synced, err error) {
	x := &branchSync{BranchSync: s, r: r}
	leave, ok := r.syncs.enter(repositoryOf(ctx, s.Folder))
	if !ok {
		return Synced{}, ErrSyncs
	}
	defer leave()
	r.backgroundWg.Add("sync")
	defer r.backgroundWg.Done("sync")
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	defer context.AfterFunc(r.shutdownCtx, func() { cancel(context.Cause(r.shutdownCtx)) })() //nolint:contextcheck // the server ends it as well as the caller

	for try := 1; ; {
		apart, err := x.exchange(ctx, &done)
		if err == nil && apart != nil {
			done.Task, err = x.handOver(ctx, apart)
		}
		if errors.Is(err, gitbranch.ErrMoved) && try < constants.MaxLandingTries {
			try++
			continue
		}
		r.Question(ctx, s.Folder) // work that waited for this goes on
		return done, err
	}
}

type branchSync struct {
	BranchSync
	r *Runner
}

// branchesApart are the two sides of a branch.
type branchesApart struct {
	branch, onto string // the branch here, and the ref of the remote
	here, there  string // the last commit of each
}

// hold keeps work from landing in the repository.
func (x *branchSync) hold(ctx context.Context) (release func(), err error) {
	limited, cancel := context.WithTimeout(ctx, constants.SyncWaitsForLanding)
	defer cancel()
	release, err = x.r.HoldRepository(limited, x.Folder)
	if err != nil && ctx.Err() == nil {
		err = &SyncError{Step: SyncTurn, Err: err}
	}
	return release, err
}

// exchange does what git can do alone. It returns the two sides when they conflict.
func (x *branchSync) exchange(ctx context.Context, done *Synced) (*branchesApart, error) {
	release, err := x.hold(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	at, err := x.look(ctx)
	if err != nil {
		return nil, err
	}
	ahead, behind, err := gitbranch.Apart(ctx, x.Folder, at.here, at.there)
	switch {
	case err != nil:
		return nil, err
	case behind > 0 && ahead == 0:
		err = gitbranch.Forward(ctx, x.Folder, at.branch, at.there)
	case behind > 0:
		err = gitbranch.Reapply(ctx, x.Folder, at.branch, at.there, x.r.tmpDir)
	}
	if _, ok := errors.AsType[*gitbranch.Conflict](err); ok {
		// The agent would work for nothing.
		return at, gitbranch.CanReplace(ctx, x.Folder, at.branch, at.there)
	}
	if err != nil {
		return nil, err
	}
	done.Got += behind
	if !x.Push {
		done.Kept = ahead
		return nil, nil
	}
	if ahead == 0 {
		return nil, nil
	}
	return nil, x.push(ctx)
}

// look asks the remote what is new there, and says where both sides are then.
func (x *branchSync) look(ctx context.Context) (at *branchesApart, err error) {
	if command, err := gitbranch.Unfinished(ctx, x.Folder); err != nil {
		return nil, err
	} else if command != "" {
		return nil, &gitbranch.InTheWay{Folder: x.Folder, Busy: true}
	}
	at = &branchesApart{branch: x.Branch}
	if x.OnMain {
		at.onto = gitbranch.Remote(gitbranch.OfRemote(ctx, x.Folder))
	}
	fetch := func() error { return gitremote.Fetch(ctx, x.Folder) }
	if x.Branch == "" {
		if at.branch, err = gitref.Branch(ctx, x.Folder); err != nil {
			return nil, err
		}
	} else if !x.OnMain {
		at.onto = gitbranch.Remote(gitbranch.Upstream(ctx, x.Folder, x.Branch))
	}
	if at.onto == "" {
		if at.onto, err = gitbranch.Followed(ctx, x.Folder); err != nil {
			return nil, err
		}
		fetch = func() error { return gitremote.FetchFollowed(ctx, x.Folder) }
	}
	if at.branch == "" || !strings.HasPrefix(at.onto, "refs/remotes/") {
		return nil, ErrFollowsNone
	}
	if err := fetch(); err != nil {
		return nil, &SyncError{Step: SyncFetch, Err: err}
	}
	if at.here, err = gitref.Tip(ctx, x.Folder, gitbranch.Local(at.branch)); err != nil {
		return nil, err
	}
	if at.there, err = gitref.Tip(ctx, x.Folder, at.onto); err != nil {
		return nil, err
	}
	if at.here == "" || at.there == "" {
		return nil, ErrFollowsNone
	}
	return at, nil
}

func (x *branchSync) push(ctx context.Context) error {
	err := gitremote.PushFollowed(ctx, x.Folder)
	if refused, ok := errors.AsType[*gitremote.Refused](err); ok && refused.Moved {
		return gitbranch.ErrMoved
	}
	if err != nil {
		return &SyncError{Step: SyncPush, Err: err}
	}
	return nil
}

// syncs knows the repositories that are being synced now.
type syncs struct {
	mu sync.Mutex
	at map[string]bool
}

func (s *syncs) enter(repo string) (leave func(), ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.at[repo] {
		return nil, false
	}
	if s.at == nil {
		s.at = map[string]bool{}
	}
	s.at[repo] = true
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.at, repo)
	}, true
}

// Syncing reports whether the branch of a folder is being synced now.
func (r *Runner) Syncing(ctx context.Context, folder string) bool {
	r.syncs.mu.Lock()
	idle := len(r.syncs.at) == 0
	r.syncs.mu.Unlock()
	if idle { // nearly always, and then git is not asked
		return false
	}
	repo := repositoryOf(ctx, folder)
	r.syncs.mu.Lock()
	defer r.syncs.mu.Unlock()
	return r.syncs.at[repo]
}
