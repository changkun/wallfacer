// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package reply writes the JSON with which the server answers a request that has succeeded.
// One that has failed is answered by package failure.
package reply

import (
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"net/http"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// JSON answers with v. Its lists and maps are written as such when they are nil, so that a
// client has one case less. A value that cannot be written is a fault of the server and
// answered as one, because nothing has been sent yet.
//
// The console is told the type of v by make api-contract, which looks for the calls of this
// function. So v has to be of a type that says what it is, also where it goes through others.
func JSON(w http.ResponseWriter, status int, v any) {
	body, err := json.Marshal(v, jsonopt.Answer)
	if err != nil {
		slog.Error("an answer cannot be written as JSON", "type", fmt.Sprintf("%T", v), "error", err)
		f := failure.Internal
		httpjson.WriteError(w, f.Status(), httpjson.Error{Code: f.Code(), Message: f.Message()})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(append(body, '\n')) // it fails when the client has gone
}
