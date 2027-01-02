// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package shipping follows accepted work until its users have it: onto the
// branch, through the checks, and into a release.
package shipping

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/place"
)

// A Host is the service that a remote lives on.
type Host interface {
	State(ctx context.Context, repo github.Repo, branch, tag string, asked []string) (github.State, error)
}

// A Place is one branch of a repository on a host.
type Place struct {
	Repo   github.Repo
	Branch string
}

// A Known is what the host said about a place last.
type Known struct {
	State github.State
	// At is when it said so. It is zero when it never answered.
	At time.Time
	// Err is why the last question was not answered. State is older then.
	Err error
}

// States asks a host for the state of places, and gives the answer to everybody
// who wants to know at that time. The number of questions depends on the places
// and not on how many pages show them.
type States struct {
	code place.Place
	host Host

	mu     sync.Mutex
	places map[Place]*asked
	read   map[string]Source // by folder, as it was read last
}

// NewStates returns States without an answer yet, for repositories whose code is in this place.
func NewStates(code place.Place, host Host) *States {
	return &States{code: code, host: host, places: map[Place]*asked{}, read: map[string]Source{}}
}

// asked is what is known about a [Place], and what the host was asked for.
type asked struct {
	// asking has room for one question. A lock would do, but whoever waits for it
	// could not leave when their page is closed.
	asking chan struct{}

	mu    sync.Mutex
	known Known
	tried time.Time // the last question, answered or not
	again time.Time // the host takes no question before
	pulls []string  // the pull requests that the last question was about
	tag   string    // the release that it was about
	// missed is the last commit of the host that was not here. A fetch that has failed is made
	// once more after retry, and one that was made did not bring it.
	missed string
	retry  time.Time
}

// Get returns what is known about p, not older than age unless the host cannot
// be asked now. tag is the newest release, or empty for whoever does not need it,
// and pulls are the IDs of the pull requests that are wanted whatever became of
// them. Another tag or another pull request is asked for at once.
func (s *States) Get(ctx context.Context, p Place, tag string, pulls []string, age time.Duration) Known {
	at := s.place(p)
	pulls = slices.Sorted(slices.Values(pulls))
	if known, ok := at.fresh(tag, pulls, age); ok {
		return known
	}
	select {
	case at.asking <- struct{}{}:
		defer func() { <-at.asking }()
	case <-ctx.Done():
		return at.last()
	}
	// Whoever waited here has the answer to the question before theirs.
	if known, ok := at.fresh(tag, pulls, age); ok {
		return known
	}
	// The answer is for everybody, so it does not end with the page that asked.
	// The host has a time limit of its own.
	state, err := s.host.State(context.WithoutCancel(ctx), p.Repo, p.Branch, tag, pulls)
	return at.set(state, err, tag, pulls)
}

// Forget drops what is known about p, after something was changed there.
func (s *States) Forget(p Place) {
	at := s.place(p)
	at.mu.Lock()
	defer at.mu.Unlock()
	at.tried = time.Time{}
}

func (s *States) place(p Place) *asked {
	s.mu.Lock()
	defer s.mu.Unlock()
	at, ok := s.places[p]
	if !ok {
		at = &asked{asking: make(chan struct{}, 1)}
		s.places[p] = at
	}
	return at
}

func (p *asked) last() Known {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.known
}

func (p *asked) fresh(tag string, pulls []string, age time.Duration) (Known, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	same := (tag == "" || p.tag == tag) && !slices.ContainsFunc(pulls, func(id string) bool { return !slices.Contains(p.pulls, id) })
	return p.known, now.Before(p.again) || same && now.Sub(p.tried) < age
}

func (p *asked) set(state github.State, err error, tag string, pulls []string) Known {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.tried, p.again = time.Now(), time.Time{}
	p.tag, p.pulls = tag, pulls
	if err == nil {
		p.known = Known{State: state, At: p.tried}
		return p.known
	}
	p.known.Err = err
	if errors.Is(err, github.ErrNotConnected) || errors.Is(err, github.ErrNoApp) {
		// Nothing was asked, and a person who connects now looks at the page next.
		p.tried = time.Time{}
	}
	if limit, ok := errors.AsType[*github.APIError](err); ok {
		p.again = limit.Again
	}
	return p.known
}
