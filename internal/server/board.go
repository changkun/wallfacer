// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"sync"
	"time"

	"latere.ai/x/pkg/pubsub"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/pkg/sse"
	"latere.ai/x/wallfacer/internal/server/directory"
)

// A teamBoard is what the computers that are connected show at the moment. Nothing
// of it is kept: what a computer shows is there for as long as the computer is.
type teamBoard struct {
	mu      sync.Mutex
	seats   map[string]*seat   // by the ID of the computer
	left    map[string]reading // of computers that are gone, by their ID
	changed *pubsub.Hub[struct{}]
}

// A reading is what a computer said last about the repositories that its person can read.
type reading struct {
	org, person  string
	repositories []string
	until        time.Time
}

// readsAfter is how long that counts once the computer is gone, so that a person can look
// from a phone while their laptop is closed. Nobody asks the hosts meanwhile, so it is also how
// long somebody can still look who may not read the code any more.
const readsAfter = 24 * time.Hour

// mostWorkspaces is how many a computer can show.
const mostWorkspaces = 200

func newTeamBoard() *teamBoard {
	return &teamBoard{seats: map[string]*seat{}, left: map[string]reading{}, changed: pubsub.NewHub(pubsub.WithReplayCapacity[struct{}](0))}
}

// join gives a computer a place until it leaves. When it connects again before its last
// connection has ended, the new one counts.
func (b *teamBoard) join(e directory.Edge) *seat {
	s := &seat{
		board: b, computer: e.ID, org: e.Org.ID, person: e.Person.ID, left: make(chan struct{}),
		work: map[string]*TeamWorkspace{}, told: map[string]chan bool{}, news: make(notice, 1), keys: make(notice, 1), rules: make(notice, 1),
	}
	b.change(func() {
		b.seats[e.ID] = s
		maps.DeleteFunc(b.left, func(_ string, r reading) bool { return time.Now().After(r.until) })
	})
	return s
}

// each calls do with every computer that is connected. It must not block.
func (b *teamBoard) each(do func(*seat)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, s := range b.seats {
		do(s)
	}
}

func (b *teamBoard) change(do func()) {
	b.mu.Lock()
	do()
	b.mu.Unlock()
	b.changed.Publish(struct{}{})
}

// in returns what a member of an organization sees of it, and who has a computer connected.
func (b *teamBoard) in(org, viewer string) (work map[string]*TeamWorkspace, connected map[string]bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	reads := b.readableTo(org, viewer)
	work, connected = map[string]*TeamWorkspace{}, map[string]bool{}
	for _, s := range b.seats {
		if s.org != org {
			continue
		}
		connected[s.person] = true
		for id, w := range s.work {
			if w.isSeenBy(viewer, reads) {
				work[id] = w
			}
		}
	}
	return work, connected
}

// readableTo returns the repositories that a member can read, as the computers of this
// member say. The board is locked.
func (b *teamBoard) readableTo(org, person string) map[string]bool {
	reads := map[string]bool{}
	add := func(repositories []string) {
		for _, r := range repositories {
			reads[r] = true
		}
	}
	for _, s := range b.seats {
		if s.org == org && s.person == person {
			add(s.reads)
		}
	}
	for computer, r := range b.left {
		if b.seats[computer] == nil && r.org == org && r.person == person && time.Now().Before(r.until) {
			add(r.repositories)
		}
	}
	return reads
}

// isSeenBy reports whether a member sees the workspace: its own person always does, and any
// other one who can read all of its repositories.
func (w *TeamWorkspace) isSeenBy(person string, reads map[string]bool) bool {
	if person == w.Person {
		return true
	}
	for _, r := range w.repositories {
		if !reads[r] {
			return false
		}
	}
	return len(w.repositories) > 0
}

// A TeamWorkspace is what a member shows of a workspace.
//
//ts:export
type TeamWorkspace struct {
	ID     string                   `json:"id"`
	Name   string                   `json:"name"`
	Person string                   `json:"person"` // the ID of the member
	Tasks  []coordinator.SharedTask `json:"tasks"`

	repositories []string // see [coordinator.SharedWork]
}

// A TeamPerson is a member on the board of their organization.
//
//ts:export
type TeamPerson struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Picture string `json:"picture,omitempty"`
	// Connected is whether a computer of theirs is. Without one there is no word of
	// what they work on.
	Connected bool `json:"connected"`
}

// A TeamWorkspaceGone names a workspace that is no longer shown.
//
//ts:export
type TeamWorkspaceGone struct {
	ID string `json:"id"`
}

// askAgain is how often a stream asks whether the person may still see it, and says
// that it is there.
const askAgain = 15 * time.Second

// streamBoard sends what the members of an organization show to the person who asks, as
// server-sent events:
//
//	workspace  one that is shown, as it is now
//	gone       one that is no longer shown
//	people     the members. The first comes after all workspaces that are there
//	heartbeat  nothing has happened
//
// It ends when the person is signed out or leaves the organization.
func (s *Server) streamBoard(w http.ResponseWriter, r *http.Request, who directory.Person) {
	ctx, slug := r.Context(), r.PathValue("org")
	place, err := s.dir.Enter(ctx, who.ID, slug)
	if err != nil {
		refuse(w, r, err, failNotFound)
		return
	}
	out, err := sse.New(w)
	if err != nil {
		failure.Internal.AnswerStranger(w, r, err)
		return
	}
	// Before the first look, so that no change falls in between.
	subscription, changes := s.board.changed.SubscribeWake()
	defer s.board.changed.UnsubscribeWake(subscription)
	again := time.NewTicker(askAgain)
	defer again.Stop()

	v := boardView{Server: s, out: out, who: who, org: place, work: map[string]*TeamWorkspace{}}
	for v.look(r) == nil {
		select {
		case <-ctx.Done():
			return
		case <-s.open.Done():
			return
		case <-changes:
		case <-again.C:
			if _, err := s.signedIn(r); errors.Is(err, directory.ErrNotFound) {
				return
			}
			v.connected = nil // Members come and go, too, and change their name.
			if out.Heartbeat() != nil {
				return
			}
		}
	}
}

// A boardView is what one viewer has been sent.
type boardView struct {
	*Server
	out *sse.Writer
	who directory.Person
	org directory.Place

	work      map[string]*TeamWorkspace
	connected map[string]bool // nil when the members have to be read again
	people    []TeamPerson
}

// look sends what has changed. It fails when the viewer is gone, or is no member.
func (v *boardView) look(r *http.Request) error {
	work, connected := v.board.in(v.org.ID, v.who.ID)
	if err := v.sendWork(work); err != nil {
		return err
	}
	if v.connected != nil && maps.Equal(connected, v.connected) {
		return nil
	}
	members, err := v.dir.Members(r.Context(), v.who.ID, v.org.Slug)
	if err != nil {
		if !errors.Is(err, directory.ErrNotFound) && r.Context().Err() == nil {
			slog.ErrorContext(r.Context(), "the board of an organization ends, because its members cannot be read", "error", err)
		}
		return err
	}
	v.connected = connected
	return v.sendPeople(members)
}

func (v *boardView) sendWork(work map[string]*TeamWorkspace) error {
	for id := range v.work {
		if work[id] == nil {
			if err := v.out.JSON("gone", TeamWorkspaceGone{ID: id}); err != nil {
				return err
			}
		}
	}
	for id, shown := range work {
		if v.work[id] != shown {
			if err := v.out.JSON("workspace", shown); err != nil {
				return err
			}
		}
	}
	v.work = work
	return nil
}

func (v *boardView) sendPeople(members []directory.Member) error {
	people := make([]TeamPerson, 0, len(members))
	for _, m := range members {
		people = append(people, TeamPerson{ID: m.ID, Name: m.Name, Picture: m.Picture, Connected: v.connected[m.ID]})
	}
	if slices.Equal(people, v.people) {
		return nil
	}
	v.people = people
	return v.out.JSON("people", people)
}
