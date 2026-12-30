// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package atwork knows which agents work at this moment, and at what. An agent that somebody
// has not started by hand, such as the one that writes a title, is found nowhere else.
package atwork

import (
	"maps"
	"slices"
	"sync"
	"time"

	"latere.ai/x/pkg/pubsub"

	"latere.ai/x/wallfacer/internal/store"
)

// A Kind is what an agent can work at.
//
//ts:export WorkKind
type Kind string

// The kinds. Each has a page of its own in the console.
const (
	Task    Kind = "task"
	Chat    Kind = "chat"
	Note    Kind = "note"
	Pull    Kind = "pull"    // a request of somebody, that no task has made
	Draft   Kind = "agent"   // the description of another agent
	Account Kind = "account" // whether an agent of it answers
)

// A Piece is what an agent works at.
//
//ts:export WorkPiece
type Piece struct {
	Kind Kind   `json:"kind"`
	ID   string `json:"id"` // among those of its kind; the number of a pull request
	// Folder is the repository of a pull request.
	Folder string `json:"folder,omitempty"`
	// Name is empty for a task and for a chat, which can get theirs from this agent.
	Name string `json:"name,omitempty"`
	// Workspace is the ID of the one that has it. Empty: it belongs to none.
	Workspace string `json:"-"`
}

// An Agent is one that works.
//
//ts:export AgentAtWork
type Agent struct {
	Piece

	Activity  store.SandboxActivity `json:"activity,omitempty"`
	StartedAt time.Time             `json:"started_at"`
}

// Agents are those that work. It is made with [New].
type Agents struct {
	changed *pubsub.Hub[struct{}]
	mu      sync.Mutex
	last    int
	all     map[int]Agent
}

// New returns a list with nobody on it.
func New() *Agents {
	return &Agents{changed: pubsub.NewHub(pubsub.WithReplayCapacity[struct{}](0)), all: map[int]Agent{}}
}

// Begin puts an agent on the list until end is called.
func (a *Agents) Begin(at Piece, activity store.SandboxActivity) (end func()) {
	a.mu.Lock()
	a.last++
	id := a.last
	a.all[id] = Agent{Piece: at, Activity: activity, StartedAt: time.Now().UTC()}
	a.mu.Unlock()
	a.changed.Publish(struct{}{})
	return func() {
		a.mu.Lock()
		delete(a.all, id)
		a.mu.Unlock()
		a.changed.Publish(struct{}{})
	}
}

// In returns the agents that work in a workspace and those that belong to none, those that
// began first before the others.
func (a *Agents) In(workspace string) []Agent {
	a.mu.Lock()
	defer a.mu.Unlock()
	found := []Agent{}
	for _, id := range slices.Sorted(maps.Keys(a.all)) {
		if agent := a.all[id]; agent.Workspace == "" || agent.Workspace == workspace {
			found = append(found, agent)
		}
	}
	return found
}

// Watch returns a channel that is told when an agent begins or ends, until stop is called.
func (a *Agents) Watch() (changed <-chan struct{}, stop func()) {
	id, changed := a.changed.SubscribeWake()
	return changed, func() { a.changed.UnsubscribeWake(id) }
}
