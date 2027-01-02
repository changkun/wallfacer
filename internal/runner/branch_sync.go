// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"sync"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/place"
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

// ErrSyncs is returned for a repository that is being synced.
var ErrSyncs = errors.New("the repository is being synced")

// SyncBranch gets the commits of the remote, puts those that only the branch here has on top of
// them, and pushes. Git does all of that alone, and the folder of the person changes only at the
// end: it is a [*place.InTheWay] when their changes without a commit do not let it. When there
// are conflicts, a task resolves them, and the branch gets both sides when that lands.
func (r *Runner) SyncBranch(ctx context.Context, s BranchSync) (done Synced, err error) {
	x := &branchSync{BranchSync: s, r: r}
	leave, ok := r.syncs.enter(r.place.Repository(s.Folder).ID(ctx))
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
		did, err := x.exchange(ctx)
		done.Got, done.Kept = done.Got+did.Got, did.Kept
		if err == nil && did.Apart != nil {
			done.Task, err = x.handOver(ctx, did)
		}
		if errors.Is(err, place.ErrMoved) && try < constants.MaxLandingTries {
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

// exchange does what the repository can do alone, while no work lands there.
func (x *branchSync) exchange(ctx context.Context) (place.Exchange, error) {
	release, err := x.hold(ctx)
	if err != nil {
		return place.Exchange{}, err
	}
	defer release()
	did, err := x.r.place.Repository(x.Folder).Sync(ctx, place.Syncing{Branch: x.Branch, OnMain: x.OnMain, Push: x.Push})
	if failed, ok := errors.AsType[*place.RemoteFailed](err); ok {
		step := SyncFetch
		if failed.Push {
			step = SyncPush
		}
		err = &SyncError{Step: step, Err: failed.Err}
	}
	return did, err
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
	repo := r.place.Repository(folder).ID(ctx)
	r.syncs.mu.Lock()
	defer r.syncs.mu.Unlock()
	return r.syncs.at[repo]
}
