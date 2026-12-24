// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"fmt"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/store"
)

// What an agent run can end in, besides an answer. An [exitError] or an
// [agentError] wraps errLimit or errSessionLost when that was the reason.
var (
	errEmptyOutput = errors.New("empty output")
	errLimit       = errors.New("the limit of the account or of the conversation is reached")
	errSessionLost = errors.New("the agent does not know the session")
)

// exitError is an agent whose process ended with an exit code and no result.
type exitError struct {
	role   string
	code   int
	stderr string
	stdout string
	reason error // errLimit, errSessionLost or nil
}

func (e *exitError) Error() string {
	s := fmt.Sprintf("%s: the agent exited with code %d: stderr=%s", e.role, e.code, truncate(e.stderr, 200))
	if e.stdout != "" {
		s += " stdout=" + truncate(e.stdout, 200)
	}
	return s
}

func (e *exitError) Unwrap() error { return e.reason }

// agentError is a failure that the agent itself reported as its result.
type agentError struct {
	role   string
	text   string
	reason error // errLimit, errSessionLost or nil
}

func (e *agentError) Error() string {
	if e.text == "" {
		return e.role + ": the agent reported an error without a message"
	}
	return e.role + ": " + e.text
}

func (e *agentError) Unwrap() error { return e.reason }

// reasonIn returns the reason that what a failed agent printed gives.
func reasonIn(output string) error {
	switch harness.ReasonOf(output) {
	case harness.ReasonLimit:
		return errLimit
	case harness.ReasonSessionLost:
		return errSessionLost
	default:
		return nil
	}
}

// classifyFailure returns the category that a failed run is stored under. The
// category decides whether the task is tried again.
func classifyFailure(err error) store.FailureCategory {
	if errors.Is(err, context.DeadlineExceeded) {
		return store.FailureCategoryTimeout
	}
	if _, ok := errors.AsType[*agentError](err); ok {
		return store.FailureCategoryAgentError
	}
	if _, ok := errors.AsType[*exitError](err); ok || errors.Is(err, errEmptyOutput) {
		return store.FailureCategoryContainerCrash
	}
	return store.FailureCategoryUnknown
}
