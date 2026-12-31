// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"sync"
	"time"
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

// atRest is what waits in the workspaces whose board is closed.
type atRest struct {
	mu    sync.Mutex
	of    map[string]*restingNeeds // by workspace
	wrong map[string]string        // by workspace, what could not be read there last
}

type restingNeeds struct {
	asked time.Time
	left  time.Time // when the board closed, or zero
	needs map[string]*need
	err   error
}

// expect notes that somebody asks for what waits in a workspace.
func (a *atRest) expect(workspace string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.of == nil {
		a.of = map[string]*restingNeeds{}
	}
	if a.of[workspace] == nil {
		a.of[workspace] = &restingNeeds{}
	}
	a.of[workspace].asked = time.Now()
}

// leftIn returns what the board has left behind. ok is false when there is nothing that is still
// good.
func (a *atRest) leftIn(workspace string) (needs map[string]*need, ok bool, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	r := a.of[workspace]
	if r == nil || r.left.IsZero() || time.Since(r.left) > restsFor {
		return nil, false, nil
	}
	return r.needs, true, r.err
}

// awaited reports whether somebody has asked for what waits in a workspace a short time ago.
func (a *atRest) awaited(workspace string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	r := a.of[workspace]
	return r != nil && time.Since(r.asked) <= askedFor
}

func (a *atRest) leave(workspace string, needs map[string]*need, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if r := a.of[workspace]; r != nil {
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

// waitingIn returns what waits in a workspace. A board that is closed is opened for it, unless it
// has left behind what waits.
func (h *Handler) waitingIn(ctx context.Context, id string) (needs map[string]*need, err error) {
	ask := func(b *Board) { needs, err = b.waiting(ctx) }
	h.atRest.expect(id)
	if h.whileOpen(id, ask) {
		return needs, err
	}
	if left, ok, err := h.atRest.leftIn(id); ok {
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
	if !b.atRest.awaited(b.id) {
		return
	}
	needs, err := b.waiting(context.Background())
	b.atRest.leave(b.id, needs, err)
}
