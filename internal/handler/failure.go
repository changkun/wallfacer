// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
)

// fail answers a request with f. cause is the developer's account of what went
// wrong and may be nil.
func fail(w http.ResponseWriter, r *http.Request, f failure.Failure, cause error) {
	f.Answer(w, r, cause)
}

// failWith is fail with further details that a client acts on, such as the id
// of the thread that holds a lock.
func failWith(w http.ResponseWriter, r *http.Request, f failure.Failure, cause error, details map[string]any) {
	f.AnswerWith(w, r, cause, details)
}

// decodeBody reads the JSON body of a request, see failure.Decode.
func decodeBody[T any](w http.ResponseWriter, r *http.Request) (*T, bool) {
	return failure.Decode[T](w, r)
}

// decodeOptionalBody is decodeBody for a request that may have no body, for
// which it returns a zero T.
func decodeOptionalBody[T any](w http.ResponseWriter, r *http.Request) (*T, bool) {
	return failure.DecodeOptional[T](w, r)
}

// refuse answers a request that is refused.
func refuse(w http.ResponseWriter, r *http.Request, f *core.Refusal) {
	if f.Theirs != nil {
		httpjson.WriteError(w, f.Theirs.Status, httpjson.Error{Code: f.Theirs.Code, Message: f.Theirs.Message})
		return
	}
	failWith(w, r, f.Failure, f.Cause, f.Details)
}
