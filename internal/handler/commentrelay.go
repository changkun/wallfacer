// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"latere.ai/x/pkg/pubsub"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/speccomment"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

var (
	// ErrCoordinatorUnavailable is returned while there is no connection to the server: nobody is
	// signed in, or it is being made.
	ErrCoordinatorUnavailable = errors.New("coordination unavailable")
	errNotConfirmed           = errors.New("the server did not confirm the comment")
)

// confirmsWithin is how long the server may take to say that it has a comment. It is long, because
// a person who is told that nothing came back has to look whether the comment is there.
const confirmsWithin = 15 * time.Second

// CommentRelay has the comments on specs that the server of a team has sent to this computer,
// and sends it those of the person. The server decides: it gives out the IDs and says who wrote
// what, and a comment is there once it has come back.
type CommentRelay struct {
	mu      sync.RWMutex
	threads map[string]map[string]speccomment.Thread // repo -> thread id -> thread
	people  map[string]speccomment.Person            // by the author ids in the threads
	sendUp  func(speccomment.Event) error            // to the server
	lost    chan struct{}                            // closed when the connection of now has ended

	changed *pubsub.Hub[struct{}] // tells that the threads here or in another relay are not as they were
	log     *slog.Logger
}

// NewCommentRelay returns an empty relay for the server of a [Team]. Wire SetSendUp to the
// connector and HandleInbound to the connector's OnInbound callback.
func (h *Handler) NewCommentRelay() *CommentRelay { return newCommentRelay(h.teamSaid) }

func newCommentRelay(changed *pubsub.Hub[struct{}]) *CommentRelay {
	return &CommentRelay{
		threads: make(map[string]map[string]speccomment.Thread),
		people:  make(map[string]speccomment.Person),
		lost:    make(chan struct{}),
		changed: changed,
		log:     slog.Default(),
	}
}

// SetSendUp names what sends to the server. Until then there is no connection.
func (r *CommentRelay) SetSendUp(fn func(speccomment.Event) error) {
	r.mu.Lock()
	r.sendUp = fn
	r.mu.Unlock()
}

// Disconnected ends the wait for what was sent over the connection that is gone: its answer
// does not come any more.
func (r *CommentRelay) Disconnected() {
	r.mu.Lock()
	close(r.lost)
	r.lost = make(chan struct{})
	r.mu.Unlock()
}

// HandleInbound takes a frame of the server. Those that are not about comments are for others.
func (r *CommentRelay) HandleInbound(data []byte) {
	env, err := coordinator.DecodeEnvelope(data)
	if err != nil || env.Type != coordinator.FrameSpecComment {
		return
	}
	var ev speccomment.Event
	if err := json.Unmarshal(data, &ev, jsonopt.Read); err != nil {
		r.log.Warn("comment relay: bad spec-comment frame", "err", err)
		return
	}
	r.apply(ev)
	r.changed.Publish(struct{}{})
}

// apply folds an authoritative event into the cache. A sync replaces the whole
// thread set for a repo; create/reply/resolve/reopen upsert the one thread by id.
func (r *CommentRelay) apply(ev speccomment.Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	maps.Copy(r.people, ev.People)
	switch ev.Op {
	case speccomment.OpSync:
		m := make(map[string]speccomment.Thread, len(ev.Threads))
		for _, t := range ev.Threads {
			m[t.ID] = t
		}
		r.threads[ev.Repo] = m
	default:
		if ev.Thread == nil {
			return
		}
		repo := cmp.Or(ev.Thread.WorkspaceID, ev.Repo)
		if r.threads[repo] == nil {
			r.threads[repo] = make(map[string]speccomment.Thread)
		}
		r.threads[repo][ev.Thread.ID] = *ev.Thread
	}
}

// Forget drops the threads and their authors, when the person does not share them any more.
func (r *CommentRelay) Forget() {
	r.mu.Lock()
	clear(r.threads)
	clear(r.people)
	r.mu.Unlock()
	r.changed.Publish(struct{}{})
}

// Watch returns what receives when the threads are not as they were. Call stop at the end.
func (r *CommentRelay) Watch() (changed <-chan struct{}, stop func()) {
	id, changed := r.changed.SubscribeWake()
	return changed, func() { r.changed.UnsubscribeWake(id) }
}

// ThreadsForRepo returns the threads of a repository, the first one first.
func (r *CommentRelay) ThreadsForRepo(repo string) []speccomment.Thread {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return slices.SortedFunc(maps.Values(r.threads[repo]), func(a, b speccomment.Thread) int { return cmp.Compare(a.ID, b.ID) })
}

// Authors returns whoever of the authors of the threads the server has named.
func (r *CommentRelay) Authors(threads []speccomment.Thread) map[string]speccomment.Person {
	r.mu.RLock()
	defer r.mu.RUnlock()
	named := make(map[string]speccomment.Person)
	for _, id := range speccomment.Authors(threads...) {
		if p, ok := r.people[id]; ok {
			named[id] = p
		}
	}
	return named
}

// Submit sends what somebody does to the server.
func (r *CommentRelay) Submit(ev speccomment.Event) error {
	r.mu.RLock()
	send := r.sendUp
	r.mu.RUnlock()
	if send == nil {
		return ErrCoordinatorUnavailable
	}
	ev.Type = coordinator.FrameSpecComment
	return send(ev)
}

// Do has the server do something, and waits until a thread of the repository is as it is meant
// to be, which it returns. If one is so already, nothing is sent.
func (r *CommentRelay) Do(ctx context.Context, ev speccomment.Event, done func(speccomment.Thread) bool) (speccomment.Thread, error) {
	find := func() (speccomment.Thread, bool) {
		threads := r.ThreadsForRepo(ev.Repo)
		i := slices.IndexFunc(threads, done)
		if i < 0 {
			return speccomment.Thread{}, false
		}
		return threads[i], true
	}
	changed, stop := r.Watch()
	defer stop()
	if t, ok := find(); ok {
		return t, nil
	}
	r.mu.RLock()
	lost := r.lost
	r.mu.RUnlock()
	if err := r.Submit(ev); err != nil {
		return speccomment.Thread{}, err
	}
	late := time.NewTimer(confirmsWithin)
	defer late.Stop()
	for {
		if t, ok := find(); ok {
			return t, nil
		}
		select {
		case <-changed:
		case <-late.C:
			return speccomment.Thread{}, errNotConfirmed
		case <-lost:
			if t, ok := find(); ok { // it came right before the end
				return t, nil
			}
			return speccomment.Thread{}, fmt.Errorf("%w: the connection has ended", errNotConfirmed)
		case <-ctx.Done():
			return speccomment.Thread{}, ctx.Err()
		}
	}
}
