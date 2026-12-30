// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"sync"
	"time"

	"latere.ai/x/wallfacer/internal/store"
)

// A page that shows the Inbox asks for it as long as it is open. If that used the boards, all of
// them would stay open, and their watchers would ask the hosts and the sources of errors at all
// hours. So a board that is open is asked without being used, and one that closes leaves behind
// what waits in it: nothing there changes before it opens again.

const (
	// askedFor is how long after a person has asked for the Inbox a board that closes leaves
	// something behind for them.
	askedFor = time.Hour
	// restsFor is how long that is good. The board is opened again then, for a moment, because
	// the app of its users can have new errors, and nobody asks for those while it is closed.
	restsFor = time.Hour
)

// atRest is what waits in the workspaces whose board is closed, for each person who asks.
type atRest struct {
	mu    sync.Mutex
	of    map[string]map[viewer]*restingNeeds // by workspace
	wrong map[string]string                   // by workspace, what could not be read there last
}

// A viewer is who sees tasks, in a form that can be a key. The zero viewer sees all.
type viewer struct {
	signedIn bool
	is       store.Principal
}

func viewerOf(who *store.Principal) viewer {
	if who == nil {
		return viewer{}
	}
	return viewer{true, *who}
}

func (v viewer) principal() *store.Principal {
	if !v.signedIn {
		return nil
	}
	return &v.is
}

type restingNeeds struct {
	asked time.Time
	left  time.Time // when the board closed, or zero
	needs map[string]*need
	err   error
}

// expect notes that somebody asks for what waits in a workspace.
func (a *atRest) expect(workspace string, who viewer) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.of == nil {
		a.of = map[string]map[viewer]*restingNeeds{}
	}
	if a.of[workspace] == nil {
		a.of[workspace] = map[viewer]*restingNeeds{}
	}
	if a.of[workspace][who] == nil {
		a.of[workspace][who] = &restingNeeds{}
	}
	a.of[workspace][who].asked = time.Now()
}

// leftFor returns what the board has left behind for somebody. ok is false when there is nothing
// that is still good.
func (a *atRest) leftFor(workspace string, who viewer) (needs map[string]*need, ok bool, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	r := a.of[workspace][who]
	if r == nil || r.left.IsZero() || time.Since(r.left) > restsFor {
		return nil, false, nil
	}
	return r.needs, true, r.err
}

// awaited returns who has asked for what waits in a workspace a short time ago, and forgets the
// others.
func (a *atRest) awaited(workspace string) (all []viewer) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for who, r := range a.of[workspace] {
		if time.Since(r.asked) > askedFor {
			delete(a.of[workspace], who)
			continue
		}
		all = append(all, who)
	}
	return all
}

func (a *atRest) leave(workspace string, who viewer, needs map[string]*need, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if r := a.of[workspace][who]; r != nil {
		r.left, r.needs, r.err = time.Now(), needs, err
	}
}

func (a *atRest) forget(workspace string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.of, workspace)
	delete(a.wrong, workspace)
}

// isNews reports whether something is wrong with a workspace that was not wrong when it was
// looked at last. The Inbox is asked for again and again, and the log says it once.
func (a *atRest) isNews(workspace string, err error) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err == nil {
		delete(a.wrong, workspace)
		return false
	}
	if a.wrong == nil {
		a.wrong = map[string]string{}
	}
	before := a.wrong[workspace]
	a.wrong[workspace] = err.Error()
	return before != err.Error()
}

// waitingIn returns what waits in a workspace for the person whom ctx names. A board that is
// closed is opened for it, unless it has left behind what waits.
func (h *Handler) waitingIn(ctx context.Context, id string) (needs map[string]*need, err error) {
	who := principalFrom(ctx)
	ask := func(b *Board) { needs, err = b.waiting(ctx, who) }
	h.atRest.expect(id, viewerOf(who))
	if h.whileOpen(id, ask) {
		return needs, err
	}
	if left, ok, err := h.atRest.leftFor(id, viewerOf(who)); ok {
		return left, err
	}
	closed := h.AtWorkspace(id, func(b *Board) error {
		b.awaitProduction(ctx)
		ask(b)
		return nil
	})
	if closed != nil {
		return nil, closed
	}
	return needs, err
}

// awaitProduction waits a moment until the sources have said for the first time what is wrong.
func (b *Board) awaitProduction(ctx context.Context) {
	soon, enough := context.WithTimeout(ctx, productionSoon)
	defer enough()
	_, _ = b.production.Read(soon, productionUnseen) // whoever reads the last answer afterwards has the same error
}

// leaveNeeds leaves behind what waits in a board that closes.
func (b *Board) leaveNeeds() {
	for _, who := range b.atRest.awaited(b.id) {
		needs, err := b.waiting(context.Background(), who.principal())
		b.atRest.leave(b.id, who, needs, err)
	}
}
