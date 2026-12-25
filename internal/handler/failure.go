// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	failures "latere.ai/x/wallfacer/internal/failure"
)

// A failure is one way in which a request can fail. Declare each once, with
// newFailure, beside the handler that uses it. Those that several handlers share
// are below.
type failure = failures.Failure

// newFailure is failures.New.
func newFailure(status int, code, message string) failure { return failures.New(status, code, message) }

var (
	failInternal       = failures.Internal
	failInvalidBody    = failures.InvalidBody
	failSignInRequired = failures.SignInRequired
	failForeignOrigin  = failures.ForeignOrigin

	failNoWorkspace = newFailure(http.StatusServiceUnavailable, "no_workspace",
		"This workspace has no folder to work in. Add one to it first.")
	failTaskNotFound = newFailure(http.StatusNotFound, "task_not_found",
		"This task does not exist or was deleted.")
)

// fail answers a request with f. cause is the developer's account of what went
// wrong and may be nil.
func fail(w http.ResponseWriter, r *http.Request, f failure, cause error) { f.Answer(w, r, cause) }

// failWith is fail with further details that a client acts on, such as the id
// of the thread that holds a lock.
func failWith(w http.ResponseWriter, r *http.Request, f failure, cause error, details map[string]any) {
	f.AnswerWith(w, r, cause, details)
}

// RefuseSignedOut answers a request that needs a signed-in caller and has none.
// It is for a server that has routes of its own beside those of a [Handler].
func RefuseSignedOut(w http.ResponseWriter, r *http.Request, cause error) {
	fail(w, r, failSignInRequired, cause)
}

// decodeBody reads the JSON body of a request, see failures.Decode.
func decodeBody[T any](w http.ResponseWriter, r *http.Request) (*T, bool) {
	return failures.Decode[T](w, r)
}

// decodeOptionalBody is decodeBody for a request that may have no body, for
// which it returns a zero T.
func decodeOptionalBody[T any](w http.ResponseWriter, r *http.Request) (*T, bool) {
	return failures.DecodeOptional[T](w, r)
}
