// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package computer is this computer as a [place.Place]: the repositories of the person, and the
// working copies of tasks beside them.
//
// It also answers where the work of a task begins, see [WorkBegins]. Everything that is done to a
// working copy still is in [latere.ai/x/wallfacer/internal/runner], which asks this package as well.
package computer

import (
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/store"
)

type computer struct{}

// New returns this computer.
func New() place.Place { return computer{} }

// Repository implements [place.Place].
func (computer) Repository(folder string) place.Repository { return repository(folder) }

// Work implements [place.Place].
func (computer) Work(task *store.Task) place.Work { return work{task} }
