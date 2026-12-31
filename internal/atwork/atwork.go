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

	"latere.ai/x/wallfacer/internal/pkg/bell"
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
	Event   Kind = "event"   // an issue or an error that is no task yet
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
	// Action is what it does at this moment. It is known only of an agent that works on a task,
	// from its first event to its last.
	Action *Action `json:"action,omitzero"`
}

// An Action is one thing that an agent does. It has no text of the agent and no answer of a tool.
//
//ts:export AgentAction
type Action struct {
	// Tool is the one that it uses, by the name that the programs have in common. Empty: it thinks.
	Tool string `json:"tool,omitempty"`
	// On is what the tool is used on, in one line: a path from the working copy on, a command, or
	// what is searched for.
	On    string    `json:"on,omitempty"`
	Since time.Time `json:"since"`
}

// actionLasts is for how long an action stays at least before another one takes its place. A file is
// read in a few milliseconds, which nobody would see, and a page that follows many agents is not
// told more often than this of each.
const actionLasts = time.Second

// Agents are those that work. It is made with [New].
type Agents struct {
	changed bell.Bell
	mu      sync.Mutex
	last    int
	all     map[int]Agent
}

// New returns a list with nobody on it.
func New() *Agents {
	return &Agents{all: map[int]Agent{}}
}

// Begin puts an agent on the list until its work ends.
func (a *Agents) Begin(at Piece, activity store.SandboxActivity) *Work {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.last++
	a.all[a.last] = Agent{Piece: at, Activity: activity, StartedAt: time.Now().UTC()}
	a.changed.Ring()
	return &Work{of: a, id: a.last}
}

// Work is what one agent on the list does, from [Agents.Begin] until End.
type Work struct {
	of *Agents
	id int

	// The rest is guarded by the mutex of the list.
	next    []Action    // that wait for their turn: a tool, a thought, or a tool and the thought after it
	shown   time.Time   // since when the action on the list is there
	waiting *time.Timer // for the end of actionLasts
}

// End takes the agent off the list.
func (w *Work) End() {
	w.of.mu.Lock()
	defer w.of.mu.Unlock()
	w.drop()
	delete(w.of.all, w.id)
	w.of.changed.Ring()
}

// Does says what the agent does from now on. When it does several things within a second, the list
// has the last tool of them, and after it that the agent thinks.
func (w *Work) Does(action Action) {
	w.of.mu.Lock()
	defer w.of.mu.Unlock()
	agent, works := w.of.all[w.id]
	if !works {
		return
	}
	last := agent.Action
	if len(w.next) > 0 {
		last = &w.next[len(w.next)-1]
	}
	if last != nil && (*last == action || last.Tool == "" && action.Tool == "") {
		return
	}
	if action.Tool != "" {
		w.next = nil
	}
	w.next = append(w.next, action)
	if w.waiting == nil {
		w.show()
	}
}

// Rests says that the agent does nothing any more, although its program still runs.
func (w *Work) Rests() {
	w.of.mu.Lock()
	defer w.of.mu.Unlock()
	w.drop()
	if agent, works := w.of.all[w.id]; works && agent.Action != nil {
		agent.Action = nil
		w.of.all[w.id] = agent
		w.of.changed.Ring()
	}
}

// drop forgets what waits. The mutex is held, as for show.
func (w *Work) drop() {
	w.next = nil
	if w.waiting != nil {
		w.waiting.Stop()
		w.waiting = nil
	}
}

// show puts the next action on the list once the one that is there has had its time.
func (w *Work) show() {
	agent, works := w.of.all[w.id]
	if !works || len(w.next) == 0 {
		return
	}
	if left := actionLasts - time.Since(w.shown); left > 0 {
		var mine *time.Timer
		mine = time.AfterFunc(left, func() {
			w.of.mu.Lock()
			defer w.of.mu.Unlock()
			if w.waiting == mine { // otherwise it was dropped when its time had come already
				w.waiting = nil
				w.show()
			}
		})
		w.waiting = mine
		return
	}
	agent.Action, w.next, w.shown = new(w.next[0]), w.next[1:], time.Now()
	w.of.all[w.id] = agent
	w.of.changed.Ring()
	w.show()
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

// Watch returns a channel that is told when an agent begins, ends or does something else, until stop
// is called.
func (a *Agents) Watch() (changed <-chan struct{}, stop func()) {
	return a.changed.Watch()
}
