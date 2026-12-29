// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package failure answers the requests that fail, in one form.
//
// Declare a failure once, with [New], beside the handler that uses it. The ones
// that every server has are here.
package failure

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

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

// Status is the status of the answer.
func (f Failure) Status() int { return f.status }

// Code is what a client branches on.
func (f Failure) Code() string { return f.code }

// Message is the sentence for the person.
func (f Failure) Message() string { return f.message }

// declared holds every failure by its code.
var declared = map[string]Failure{}

// New declares a failure. A code belongs to one of them, because a client that
// sees it must know which sentence and status came with it. New is for package
// variables: it panics when the code is taken, and when the failure does not
// have the form that every client and reader expects.
func New(status int, code, message string) Failure {
	f := Failure{status: status, code: code, message: message}
	if _, taken := declared[code]; taken {
		panic("failure: code declared twice: " + code)
	}
	if wrong := f.wrong(); wrong != "" {
		panic("failure: " + code + ": " + wrong)
	}
	declared[code] = f
	return f
}

var codes = regexp.MustCompile(`^[a-z0-9]+(_[a-z0-9]+)*$`)

// wrong says what is wrong with the form of f, or nothing.
func (f Failure) wrong() string {
	switch first, _ := utf8.DecodeRuneInString(f.message); {
	case f.status < 400 || http.StatusText(f.status) == "":
		return fmt.Sprintf("the status %d is no failure", f.status)
	case !codes.MatchString(f.code):
		return "the code is not in snake case"
	case !unicode.IsUpper(first) || !strings.HasSuffix(f.message, ".") && !strings.HasSuffix(f.message, "?"):
		return "the message is not a sentence"
	}
	for _, inside := range []string{"%", "_", "UUID", "nil", "handler", "store "} {
		if strings.Contains(f.message, inside) {
			return fmt.Sprintf("the message contains %q, which the reader cannot place", inside)
		}
	}
	return ""
}

// What every server can answer.
var (
	Internal = New(http.StatusInternalServerError, "internal",
		"Something went wrong. See the server log.")
	BodyTooLarge = New(http.StatusRequestEntityTooLarge, "body_too_large",
		"The request is too large.")
	InvalidBody = New(http.StatusBadRequest, "invalid_body",
		"The request is not valid.")
	SignInRequired = New(http.StatusUnauthorized, "sign_in_required",
		"Sign in to do this.")
	ForeignOrigin = New(http.StatusForbidden, "foreign_origin",
		"This request came from another website and was blocked.")
	NoStreaming = New(http.StatusInternalServerError, "streaming_unsupported",
		"Live updates are not available. Reload the page to see changes.")
)

// Answer answers a request with f. The cause is the developer's account of what
// went wrong and may be nil. It is sent as details.reason, and logged when the
// fault is the server's.
func (f Failure) Answer(w http.ResponseWriter, r *http.Request, cause error) {
	f.AnswerWith(w, r, cause, nil)
}

// AnswerWith is Answer with further details that a client acts on, such as the
// id of what holds a lock.
func (f Failure) AnswerWith(w http.ResponseWriter, r *http.Request, cause error, details map[string]any) {
	if cause != nil {
		if details == nil {
			details = map[string]any{}
		}
		details["reason"] = cause.Error()
	}
	f.log(r, cause)
	f.write(w, details)
}

// AnswerStranger is Answer for a server whose callers do not run it. The cause
// can name the database or another machine behind it, so it is in the log alone.
func (f Failure) AnswerStranger(w http.ResponseWriter, r *http.Request, cause error) {
	f.log(r, cause)
	f.write(w, nil)
}

// log records a fault of the server. Work that was given up because the page that had asked has
// gone is none.
func (f Failure) log(r *http.Request, cause error) {
	if f.status >= http.StatusInternalServerError && !errors.Is(r.Context().Err(), context.Canceled) {
		slog.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "code", f.code, "error", cause)
	}
}

func (f Failure) write(w http.ResponseWriter, details map[string]any) {
	httpjson.WriteError(w, f.status, httpjson.Error{Code: f.code, Message: f.message, Details: details})
}

// ReadBody reads a body that is stored as it is. It answers the request when it
// returns false.
func ReadBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	body, err := io.ReadAll(r.Body)
	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		BodyTooLarge.Answer(w, r, err)
		return nil, false
	}
	if err != nil {
		InvalidBody.Answer(w, r, err)
		return nil, false
	}
	return body, true
}

// Decode reads the JSON body of a request into a new T. A field that T does not
// have and anything after the first value are refused, so a misspelled field is
// an error instead of being ignored. It answers the request when it returns
// false.
func Decode[T any](w http.ResponseWriter, r *http.Request) (*T, bool) {
	return decode[T](w, r, false)
}

// DecodeOptional is Decode for a request that may have no body, for which it
// returns a zero T.
func DecodeOptional[T any](w http.ResponseWriter, r *http.Request) (*T, bool) {
	return decode[T](w, r, true)
}

func decode[T any](w http.ResponseWriter, r *http.Request, optional bool) (*T, bool) {
	body, ok := ReadBody(w, r)
	if !ok {
		return nil, false
	}
	v := new(T)
	if len(body) == 0 && optional {
		return v, true
	}
	if err := json.Unmarshal(body, v, jsonopt.Read, json.RejectUnknownMembers(true)); err != nil {
		InvalidBody.Answer(w, r, err)
		return nil, false
	}
	return v, true
}
