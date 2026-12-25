// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"testing"
)

// An address with a broken id is answered with the same failure on every
// route, and names what it could not read.
func TestRequest_BrokenID(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	for _, path := range []string{"/api/tasks/7/events", "/api/tasks/7/logs"} {
		wantReply(t, a.do(http.MethodGet, path, ""), http.StatusBadRequest, `"code":"invalid_id"`)
	}
}
