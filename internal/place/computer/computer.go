// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package computer is this computer as a [place.Place]: the repositories of the person, and the
// working copies of tasks beside them.
//
// Agents and the commands of hooks run here, in the working copy of a task or in another folder. It
// also answers where the work of a task begins, see [WorkBegins]. What makes, repairs, lands and
// removes working copies still is in [latere.ai/x/wallfacer/internal/runner], which asks this
// package as well.
package computer

import (
	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/store"
)

// computer can be compared, as a place is part of what names a spec.
type computer struct{ agents *agents }

// New returns this computer for whoever only asks for code: no agent works there.
func New() place.Place { return computer{} }

// With returns this computer with agents whose programs this backend starts. A server has one,
// because the backend counts the agents that work at the same time.
func With(programs executor.Backend) place.Place { return computer{&agents{programs}} }

// Repository implements [place.Place].
func (computer) Repository(folder string) place.Repository { return repository(folder) }

// Work implements [place.Place].
func (computer) Work(task *store.Task) place.Work { return work{task} }
