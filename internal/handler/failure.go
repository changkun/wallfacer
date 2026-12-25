// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// A failure is one way a request can fail. code is stable and is what a client
// branches on; message is the one sentence the person using the console or the
// command line reads, so it says what happened and what to do next in their
// words. What went wrong inside belongs in the cause given to fail.
//
// Declare a failure once, with newFailure, beside the handler that uses it.
// The ones several handlers share are below.
type failure struct {
	status  int
	code    string
	message string
}

// failures holds every declared failure by code.
var failures = map[string]failure{}

// newFailure declares a failure. A code belongs to one failure, because a
// client that sees it must know which sentence and status came with it.
func newFailure(status int, code, message string) failure {
	if _, taken := failures[code]; taken {
		panic("handler: failure code declared twice: " + code)
	}
	f := failure{status: status, code: code, message: message}
	failures[code] = f
	return f
}

var (
	failInternal = newFailure(http.StatusInternalServerError, "internal",
		"The request could not be completed. The server log has the reason.")
	failBodyTooLarge = newFailure(http.StatusRequestEntityTooLarge, "body_too_large",
		"The request is too large.")
	failInvalidBody = newFailure(http.StatusBadRequest, "invalid_body",
		"The request is not in the expected form.")
	failNoWorkspace = newFailure(http.StatusServiceUnavailable, "no_workspace",
		"This workspace has no folder to work in. Add one to it first.")
	failSignInRequired = newFailure(http.StatusUnauthorized, "sign_in_required",
		"Sign in to do this.")
	failTaskNotFound = newFailure(http.StatusNotFound, "task_not_found",
		"This task does not exist or was deleted.")
)

// fail answers a request with f. cause is the developer's account of what went
// wrong and may be nil; it is sent as details.reason, and logged when the fault
// is the server's.
func fail(w http.ResponseWriter, r *http.Request, f failure, cause error) {
	failWith(w, r, f, cause, nil)
}

// failWith is fail with further details that a client acts on, such as the id
// of the thread that holds a lock.
func failWith(w http.ResponseWriter, r *http.Request, f failure, cause error, details map[string]any) {
	if cause != nil {
		if details == nil {
			details = map[string]any{}
		}
		details["reason"] = cause.Error()
	}
	if f.status >= http.StatusInternalServerError {
		logger.Handler.Error("request failed",
			"method", r.Method, "path", r.URL.Path, "code", f.code, "error", cause)
	}
	httpjson.WriteError(w, f.status, httpjson.Error{Code: f.code, Message: f.message, Details: details})
}

// RefuseSignedOut answers a request that needs a signed-in caller and has none.
// It is for a server that has routes of its own beside those of a [Handler].
func RefuseSignedOut(w http.ResponseWriter, r *http.Request, cause error) {
	fail(w, r, failSignInRequired, cause)
}

// decodeBody reads the request's JSON body into a new T. A field T does not
// have and anything after the first value are refused, so a misspelled field
// is an error instead of being ignored. It answers the request when it
// returns false.
func decodeBody[T any](w http.ResponseWriter, r *http.Request) (*T, bool) {
	return decode[T](w, r, false)
}

// decodeOptionalBody is decodeBody for a request that may have no body, for
// which it returns a zero T.
func decodeOptionalBody[T any](w http.ResponseWriter, r *http.Request) (*T, bool) {
	return decode[T](w, r, true)
}

// readBody reads a body that is stored as it is. It answers the request when it
// returns false.
func readBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	body, err := io.ReadAll(r.Body)
	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		fail(w, r, failBodyTooLarge, err)
		return nil, false
	}
	if err != nil {
		fail(w, r, failInvalidBody, err)
		return nil, false
	}
	return body, true
}

func decode[T any](w http.ResponseWriter, r *http.Request, optional bool) (*T, bool) {
	body, ok := readBody(w, r)
	if !ok {
		return nil, false
	}
	v := new(T)
	if len(body) == 0 && optional {
		return v, true
	}
	err := json.Unmarshal(body, v, jsonopt.Read, json.RejectUnknownMembers(true))
	if err != nil {
		fail(w, r, failInvalidBody, err)
		return nil, false
	}
	return v, true
}
