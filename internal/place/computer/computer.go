// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package computer is this computer as a [place.Place]: the repositories of the person, and the
// working copies of tasks beside them.
//
// Agents and the commands of hooks run here, in the working copy of a task or in another folder. It
// also makes, repairs, puts away and removes these copies, and tells what was done in them. What
// lands work still is in [latere.ai/x/wallfacer/internal/runner], which asks this package itself
// where the work begins, see [ForkPoint].
package computer

import (
	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/store"
)

// computer can be compared, as a place is part of what names a spec.
type computer struct {
	agents    *agents
	rooms     string // the folder that the rooms of working copies are in; empty for none
	temporary string // the folder for what is needed during one call; empty for that of the system
}

// New returns this computer for whoever only asks for code: no agent works there, and it gets no new
// working copies.
func New() place.Place { return computer{} }

// With returns this computer with agents whose programs this backend starts, and with the working
// copies that are in a folder. A server has one, because the backend counts the agents that work at the
// same time. Without a backend no agent works there. The folder temporary is for what is needed
// during one call, and empty for that of the system.
func With(programs executor.Backend, copies, temporary string) place.Place {
	c := computer{rooms: copies, temporary: temporary}
	if programs != nil {
		c.agents = &agents{programs}
	}
	return c
}

// Repository implements [place.Place].
func (c computer) Repository(folder string) place.Repository {
	return syncing{repository(folder), c.temporary}
}

// Work implements [place.Place].
func (c computer) Work(task *store.Task) place.Work { return work{task, c.rooms} }
