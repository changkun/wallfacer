// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package work

import (
	"errors"
	"fmt"

	"latere.ai/x/wallfacer/internal/store"
)

var (
	// ErrChanged is returned for a task that is not as it was when it was looked at, for which
	// a condition does not hold any more, or that somebody else is changing.
	ErrChanged = errors.New("the task has changed in the meantime")
	// ErrPartsOpen is returned for a task whose work is not finished, because others still do a
	// part of it.
	ErrPartsOpen = errors.New("parts of the task are not finished")
	// ErrNoAgents is returned while no agent can be started, for whoever is not a person.
	ErrNoAgents = errors.New("agents cannot be started at present")
	// ErrNotRepeatable is returned for a run of a hook that the task has not, or that was at a
	// moment which does not come again.
	ErrNotRepeatable = errors.New("the hook cannot run again on this task")
)

// NoRoomError is returned when as many agents are at work as may be.
type NoRoomError struct{ Limit int }

func (e *NoRoomError) Error() string {
	return fmt.Sprintf("there is no room beside the %d agents that may work at once", e.Limit)
}

// StatusError is returned for a change that a task does not allow in its status.
type StatusError struct{ Status store.TaskStatus }

func (e *StatusError) Error() string { return fmt.Sprintf("the task is %s", e.Status) }

// lacksRoom reports whether a task has to wait for others before an agent begins with it.
func lacksRoom(err error) bool {
	_, full := errors.AsType[*NoRoomError](err)
	return full || errors.Is(err, ErrNoAgents)
}

// IsRefusal reports whether a change was not made because of how things stand by now. Nothing
// went wrong then, and who works by itself looks again later.
func IsRefusal(err error) bool {
	_, wrong := errors.AsType[*StatusError](err)
	return wrong || lacksRoom(err) || errors.Is(err, ErrChanged) || errors.Is(err, ErrPartsOpen) || errors.Is(err, store.ErrTaskNotFound) || errors.Is(err, store.ErrNoAutoRetryLeft)
}
