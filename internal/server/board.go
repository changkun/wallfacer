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
	seats   map[string]*seat // by the ID of the computer
	changed *pubsub.Hub[struct{}]
}

// A seat is the place of a computer that is connected.
type seat struct {
	org, person string
	work        map[string]*TeamWorkspace // by its ID; none is changed once it is here
}

// mostWorkspaces is how many a computer can show.
const mostWorkspaces = 200

func newTeamBoard() *teamBoard {
	return &teamBoard{seats: map[string]*seat{}, changed: pubsub.NewHub(pubsub.WithReplayCapacity[struct{}](0))}
}

// join gives a computer a place until leave is called. When it connects again before
// its last connection has ended, the new one counts.
func (b *teamBoard) join(e directory.Edge) (show func(coordinator.SharedWork), leave func()) {
	s := &seat{org: e.Org.ID, person: e.Person.ID, work: map[string]*TeamWorkspace{}}
	b.change(func() { b.seats[e.ID] = s })
	show = func(w coordinator.SharedWork) {
		id := e.ID + "/" + w.Workspace
		b.change(func() {
			if !w.Shown {
				delete(s.work, id)
			} else if s.work[id] != nil || len(s.work) < mostWorkspaces {
				s.work[id] = &TeamWorkspace{ID: id, Name: w.Name, Person: s.person, Tasks: w.Tasks}
			}
		})
	}
	leave = func() {
		b.change(func() {
			if b.seats[e.ID] == s {
				delete(b.seats, e.ID)
			}
		})
	}
	return show, leave
}

func (b *teamBoard) change(do func()) {
	b.mu.Lock()
	do()
	b.mu.Unlock()
	b.changed.Publish(struct{}{})
}

// in returns what there is in an organization, and who has a computer connected.
func (b *teamBoard) in(org string) (work map[string]*TeamWorkspace, connected map[string]bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	work, connected = map[string]*TeamWorkspace{}, map[string]bool{}
	for _, s := range b.seats {
		if s.org == org {
			maps.Copy(work, s.work)
			connected[s.person] = true
		}
	}
	return work, connected
}

// A TeamWorkspace is what a member shows of a workspace.
//
//ts:export
type TeamWorkspace struct {
	ID     string                   `json:"id"`
	Name   string                   `json:"name"`
	Person string                   `json:"person"` // the ID of the member
	Tasks  []coordinator.SharedTask `json:"tasks"`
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

// streamBoard sends what the members of an organization show as server-sent events:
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
	work, connected := v.board.in(v.org.ID)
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
