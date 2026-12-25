// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package failure answers the requests that fail, in one form.
//
// Declare a failure once, with [New], beside the handler that uses it. The ones
// that every server has are here.
package failure

import (
	"encoding/json/v2"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// A Failure is one way in which a request can fail. Its code is stable and is
// what a client branches on. Its message is the one sentence that the person in
// front of the console or the command line reads: what happened and what to do
// next, in their words. What went wrong inside belongs in the cause that is
// given to Answer.
type Failure struct {
	status  int
	code    string
	message string
}

// declared holds every failure by its code.
var declared = map[string]Failure{}

// New declares a failure. A code belongs to one of them, because a client that
// sees it must know which sentence and status came with it. It is for package
// variables, and panics when the code is taken.
func New(status int, code, message string) Failure {
	if _, taken := declared[code]; taken {
		panic("failure: code declared twice: " + code)
	}
	f := Failure{status: status, code: code, message: message}
	declared[code] = f
	return f
}

// What every server can answer.
var (
	Internal = New(http.StatusInternalServerError, "internal",
		"The request could not be completed. The server log has the reason.")
	BodyTooLarge = New(http.StatusRequestEntityTooLarge, "body_too_large",
		"The request is too large.")
	InvalidBody = New(http.StatusBadRequest, "invalid_body",
		"The request is not in the expected form.")
	SignInRequired = New(http.StatusUnauthorized, "sign_in_required",
		"Sign in to do this.")
	ForeignOrigin = New(http.StatusForbidden, "foreign_origin",
		"This request came from another website and was refused.")
)

// Answer answers a request with f. The cause is the developer's account of what
// went wrong and may be nil. It is sent as details.reason, and logged when the
// fault is the server's.
func (f Failure) Answer(w http.ResponseWriter, r *http.Request, cause error) {
	var details map[string]any
	if cause != nil {
		details = map[string]any{"reason": cause.Error()}
	}
	if f.status >= http.StatusInternalServerError {
		slog.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "code", f.code, "error", cause)
	}
	httpjson.WriteError(w, f.status, httpjson.Error{Code: f.code, Message: f.message, Details: details})
}

// Decode reads the JSON body of a request into a new T. A field that T does not
// have and anything after the first value are refused, so a misspelled field is
// an error instead of being ignored. It answers the request when it returns
// false.
func Decode[T any](w http.ResponseWriter, r *http.Request) (*T, bool) {
	body, err := io.ReadAll(r.Body)
	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		BodyTooLarge.Answer(w, r, err)
		return nil, false
	}
	v := new(T)
	if err == nil {
		err = json.Unmarshal(body, v, jsonopt.Read, json.RejectUnknownMembers(true))
	}
	if err != nil {
		InvalidBody.Answer(w, r, err)
		return nil, false
	}
	return v, true
}
