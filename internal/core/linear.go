// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"errors"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/issues"
	"latere.ai/x/wallfacer/internal/linear"
)

var (
	failLinearUnavailable = failure.New(failure.Upstream, "linear_unavailable",
		"Linear is not responding. Try again in a few minutes.")
	failLinearNotConnected = failure.New(failure.NotSignedIn, "linear_not_connected",
		"Linear is not connected. Connect it in Settings › Connections.")
	failLinearEnded = failure.New(failure.NotSignedIn, "linear_connection_ended",
		"Linear rejected the saved API key. Enter a new one in Settings › Connections.")
	failLinearRateLimit = failure.New(failure.TooOften, "linear_rate_limit",
		"Linear's request limit is reached. Try again later.")
	failLinearForbidden = failure.New(failure.Forbidden, "linear_forbidden",
		"The Linear API key needs read and write access.")
	failLinearNotFound = failure.New(failure.NotFound, "linear_not_found",
		"The issue or team was not found in Linear, or your account has no access to it.")
	failLinearRefused = failure.New(failure.Conflict, "linear_refused",
		"Linear rejected the request.")
	failLinearNotRead = failure.New(failure.Fault, "linear_connection_not_read",
		"The Linear connection could not be read. See the server log.")
	failLinearNotSaved = failure.New(failure.Fault, "linear_not_saved",
		"The API key could not be saved. See the server log.")
)

// SetLinear sets the connection to Linear. Without one, nothing here asks Linear.
func (a *App) SetLinear(c *linear.Connection) { a.linear = c }

// Linear returns the connection to Linear, or nil without one.
func (a *App) Linear() *linear.Connection { return a.linear }

// LinearFailure returns the answer for a question that Linear, or the connection to it,
// refused.
func LinearFailure(err error) failure.Failure {
	switch {
	case errors.Is(err, linear.ErrNotRead):
		return failLinearNotRead
	case errors.Is(err, linear.ErrNotKept):
		return failLinearNotSaved
	case errors.Is(err, issues.ErrNotConnected):
		return failLinearNotConnected
	case errors.Is(err, issues.ErrEnded):
		return failLinearEnded
	case errors.Is(err, issues.ErrLimited):
		return failLinearRateLimit
	case errors.Is(err, issues.ErrForbidden):
		return failLinearForbidden
	case errors.Is(err, issues.ErrNotFound):
		return failLinearNotFound
	case errors.Is(err, issues.ErrRefused):
		return failLinearRefused
	}
	return failLinearUnavailable
}
