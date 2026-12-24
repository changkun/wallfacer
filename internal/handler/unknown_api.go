// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"strings"
)

var (
	failUnknownEndpoint = newFailure(http.StatusNotFound, "unknown_endpoint",
		"This server has no such endpoint. Reload the page, or update Wallfacer.")
	failMethodNotAllowed = newFailure(http.StatusMethodNotAllowed, "method_not_allowed",
		"This server does not take this kind of request here. Reload the page, or update Wallfacer.")
)

// MountUnknownAPI answers every address under /api/ that mux has no route for.
// Without it such an address gets the page of the console, which a client takes
// for a success. A known address with another method is 405.
func MountUnknownAPI(mux *http.ServeMux) {
	methods := []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}
	unknown := func(method string) string { return method + " /api/" }
	refuse := func(w http.ResponseWriter, r *http.Request) {
		var allowed []string
		for _, method := range methods {
			other := r.Clone(r.Context())
			other.Method = method
			if _, matched := mux.Handler(other); matched != unknown(method) {
				allowed = append(allowed, method)
				if method == http.MethodGet {
					allowed = append(allowed, http.MethodHead)
				}
			}
		}
		if len(allowed) == 0 {
			fail(w, r, failUnknownEndpoint, nil)
			return
		}
		w.Header().Set("Allow", strings.Join(allowed, ", "))
		fail(w, r, failMethodNotAllowed, nil)
	}
	// One pattern per method, since one for all of them conflicts with the
	// "GET /" of the console. The one for GET takes HEAD as well.
	for _, method := range methods {
		mux.HandleFunc(unknown(method), refuse)
	}
}
